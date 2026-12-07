package utils

import (
	"errors"
	"fmt"
	"github.com/gopxl/pixel/v2"
	"image/color"
	"iter"
	"reflect"
	"strconv"
	"unicode"

	"gopkg.in/ini.v1"
)

// Color_from_RGBstring converts an ini file colour string (e.g. "R255g128b0") into a color.RGBA
// The components can be in any order because I can never remember what the standard is.
// The alpha part of RGBA just gets set to 0xFF (full opacity) if omitted
// (r, g, and b get set to 0 if omitted, which means "g42" or even an empty string is technically a valid color string, but please don't do that)
func Colour_from_RGBstring(str string) (color.RGBA, error) {
	out := color.RGBA{0, 0, 0, 0xFF}

	name := rune(0)
	numstr := ""
	for _, r := range str + "!" { // "!" makes sure the final colour index gets processed.  Yee-Ha.
		if unicode.IsDigit(r) {
			numstr += string(r)
		} else {
			if name != 0 {
				number, _ := strconv.Atoi(numstr)
				if number > 255 {
					number = 255
				}
				switch name {
				case 'r', 'R':
					out.R = uint8(number)
				case 'g', 'G':
					out.G = uint8(number)
				case 'b', 'B':
					out.B = uint8(number)
				case 'a', 'A':
					out.A = uint8(number)
				default:
					return out, errors.New("Unexpected colour index (not 'r', 'b' or 'g'): " + string(name))
				}
				numstr = ""
			}
			name = r
		}
	}
	return out, nil
}

func Load_from_config_file(section string, destination interface{}) {
	for _, file := range []string{"zyxoverlay.ini", "zyxoverlay2.ini"} {
		ini_data, err := ini.Load(file)
		if err != nil {
			fmt.Println("Failed to load ini file:", file, err)
		} else {
			sec := ini_data.Section(section)
			sec.MapTo(destination)

			// ini.MapTo fails with no error, probably because it does not understand color.RGBA, so we don't use it here
			rc := reflect.ValueOf(destination).Elem() //reflect pointer and follow it in reflectland to make things addressible
			for i := 0; i < rc.NumField(); i++ {
				name := rc.Type().Field(i).Name
				if sec.HasKey(name) {
					ptr, is_rgba := (rc.Field(i).Addr().Interface().(*color.RGBA))
					if !is_rgba {
						continue
					}

					col, err := Colour_from_RGBstring(sec.Key(name).String())
					if err != nil {
						fmt.Println("Could not decipher ", name, err)
						continue
					}
					*ptr = col
				}
			}
		}
	}
}

// TODO: unduplicate
type can_draw interface {
	Draw(target pixel.Target)
}

func Draw_things[O can_draw, I iter.Seq[O]](i I, here pixel.Target) {
	for t := range i {
		t.Draw(here)
	}
}
