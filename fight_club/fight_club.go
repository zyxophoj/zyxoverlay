package fight_club

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"maps"
	"math"
	"math/rand"
	"os"
	"reflect"
	"slices"
	"strconv"

	"golang.org/x/image/font/basicfont"
	"gopkg.in/ini.v1"

	"github.com/gopxl/pixel/v2"
	"github.com/gopxl/pixel/v2/ext/text"

	"zyxoverlay/batman_words"
	"zyxoverlay/utils"
)

func rand_from[K any](src []K) K {
	return src[rand.Intn(len(src))]
}

func solid_rect_sprite(rect pixel.Rect, colour color.RGBA) *pixel.Sprite {
	pd := pixel.MakePictureData(rect)
	for i := range pd.Pix {
		pd.Pix[i] = colour
	}
	return pixel.NewSprite(pd, pd.Bounds())
}

type Config struct {
	ArenaWidth         float64
	ArenaHeight        float64
	TextHeight         float64
	PushHeight         float64
	PushSpeed          float64
	MaxActivePlatforms int
	MaxPlatformLife    float64
	Gravity            float64
	DudeWidth          float64
	DudeHeight         float64
	MaxWalkSpeed       float64
	MinWalkSpeed       float64
	PlatformPadding    float64
	TeabagTime         float64
	TeabagHeal         float64
	CorpseBounciness   float64
	StartingHitpoints  float64
	DudeWallBounce     float64
	CorpseWallBounce   float64
	CorpseDrag         float64
}

type Colours struct {
	NameText      color.RGBA
	PlatformText  color.RGBA
	HitpointsText color.RGBA
	Platform      color.RGBA
	Violence      color.RGBA // It makes sense in context, I promise
}

type fight_club_globals struct {
	cfg     Config
	colours Colours
	atlas   *text.Atlas
	sprites map[string]*pixel.Sprite
}

var FIGHT_CLUB_GLOBALS = &fight_club_globals{}

func get_config() (*Config, *Colours, *text.Atlas) {
	if FIGHT_CLUB_GLOBALS.atlas == nil {

		FIGHT_CLUB_GLOBALS.cfg = Config{
			ArenaHeight:        0,
			ArenaWidth:         0,
			TextHeight:         13,
			PushHeight:         75,
			PushSpeed:          15,
			MaxActivePlatforms: 5,
			MaxPlatformLife:    60,
			Gravity:            -250.0,
			DudeWidth:          20,
			DudeHeight:         50,
			MaxWalkSpeed:       150,
			MinWalkSpeed:       50,
			TeabagTime:         0.8,
			TeabagHeal:         20,
			CorpseBounciness:   0.4,
			StartingHitpoints:  99,
			DudeWallBounce:     0.95,
			CorpseWallBounce:   0.9,
			CorpseDrag:         2,
		}

		FIGHT_CLUB_GLOBALS.colours = Colours{
			PlatformText:  color.RGBA{0xFF, 0xFF, 0xFF, 0xFF},
			NameText:      color.RGBA{0xFF, 0, 0, 0xFF},
			HitpointsText: color.RGBA{0x80, 0, 0, 0xFF},
			Platform:      color.RGBA{0, 0, 0x80, 0xFF},
			Violence:      color.RGBA{0x80, 0x80, 0xFF, 0xFF},
		}

		ini_data, err := ini.Load("zyxoverlay.ini")
		if err != nil {
			fmt.Println("Failed to load ini file!!!", err)
		} else {
			sec := ini_data.Section("fight_club")
			sec.MapTo(&FIGHT_CLUB_GLOBALS.cfg)

			// ini.MapTo fails with no error, probably because it does not understand color.RGBA, so we don't use it here
			rc := reflect.ValueOf(&FIGHT_CLUB_GLOBALS.colours).Elem() //reflect pointer and follow it in reflectland to make things addressible
			for i := 0; i < rc.NumField(); i++ {
				name := rc.Type().Field(i).Name
				if sec.HasKey(name) {
					col, err := utils.Colour_from_RGBstring(sec.Key(name).String())
					if err != nil {
						fmt.Println("Could not decipher ", name, err)
						continue
					}

					*(rc.Field(i).Addr().Interface().(*color.RGBA)) = col
				}
			}
		}

		// TODO: try to pick a font based on TextHeight
		FIGHT_CLUB_GLOBALS.atlas = text.NewAtlas(basicfont.Face7x13, text.ASCII)
	}

	return &FIGHT_CLUB_GLOBALS.cfg, &FIGHT_CLUB_GLOBALS.colours, FIGHT_CLUB_GLOBALS.atlas
}

type image_id int

const (
	Dude image_id = iota
	DudeTeabag
	Corpse

	ImageEnd
	ImageStart = Dude
)

// get_sprite gets a sprite made out of an image file
// only the first call loads a file; subsequent calls use a cache
// The type-safety here is a bit illusory since any int literal can be auto-converted to image_id.
func get_sprite(name image_id) *pixel.Sprite {
	filename := "images/" + map[image_id]string{
		Dude:       "dude",
		DudeTeabag: "dudeteabag",
		Corpse:     "corpse",
	}[name] + ".png"
	current := FIGHT_CLUB_GLOBALS.sprites[filename]
	if current != nil {
		return current
	}

	fmt.Println("loading", filename)
	file, err := os.Open(filename)
	if err != nil {
		fmt.Println(err)
		return nil
	}
	defer file.Close()
	img, _, err := image.Decode(file)
	if err != nil {
		fmt.Println(err)
		return nil
	}
	dude_pic := pixel.PictureDataFromImage(img)
	out := pixel.NewSprite(dude_pic, dude_pic.Bounds())

	if FIGHT_CLUB_GLOBALS.sprites == nil {
		FIGHT_CLUB_GLOBALS.sprites = map[string]*pixel.Sprite{}
	}
	FIGHT_CLUB_GLOBALS.sprites[filename] = out
	return out
}

type Fight_club struct {
	queued_platforms []*platform // oldest first
	active_platforms []*platform
	dudes            map[string]*dude
	corpses          map[*corpse]bool
	effects          map[*effect]bool
	pushing          bool
	push_height      float64
}

func New_fight_club(width float64, height float64) (*Fight_club, error) {
	for si := ImageStart; si < ImageEnd; si += 1 {
		if get_sprite(si) == nil {
			return nil, errors.New(fmt.Sprintf("Missing image: %v", si))
		}
	}
	fc := Fight_club{}
	fc.dudes = map[string]*dude{}
	fc.corpses = map[*corpse]bool{}
	fc.effects = map[*effect]bool{}

	cfg, _, _ := get_config()
	cfg.ArenaWidth = width
	cfg.ArenaHeight = height

	return &fc, nil
}

func (fc *Fight_club) Tick(seconds float64) {
	fc.active_platforms, fc.queued_platforms = platform_processing(seconds, fc.active_platforms, fc.queued_platforms, &fc.pushing, &fc.push_height)
	dude_processing(seconds, fc.dudes)
	corpse_processing(seconds, fc.corpses)
	effect_processing(seconds, fc.effects)

	// Order matters, sometimes.
	// In particular, dude_on_corpse happens *before* dude_on_dude to prevent automatic teabagging of a kill;
	// having movement after corpses are created but before they can be teabagged allows the teabagger to turn around and walk away
	// (or the corpse to be hurled away in the case of a fatal backstab)
	dude_on_platform_interactions(fc.dudes, fc.active_platforms)
	dude_on_corpse_interactions(fc.dudes, fc.corpses, fc.effects)
	dude_on_dude_interactions(fc.dudes, fc.corpses, fc.effects)
	corpse_on_platform_interactions(fc.corpses, fc.active_platforms)
}

func (fc *Fight_club) Handle_message(name string, text string) {
	fc.queued_platforms = append(fc.queued_platforms, make_platform(name+": "+text))

	if fc.dudes[name] == nil {
		fc.dudes[name] = make_dude(name)
	}
}

func (fc *Fight_club) Draw(target pixel.Target) {
	utils.Draw_things(slices.Values(fc.active_platforms), target)
	utils.Draw_things(maps.Values(fc.dudes), target)
	utils.Draw_things(maps.Keys(fc.corpses), target)
	utils.Draw_things(maps.Keys(fc.effects), target)
}

type platform struct {
	sprite *pixel.Sprite
	text   *text.Text

	rect pixel.Rect

	// These are relative to top left of rect
	sprite_offset pixel.Vec
	text_offset   pixel.Vec

	age float64
}

func make_platform(message string) *platform {
	cfg, colours, atlas := get_config()

	plat_text := text.New(pixel.V(0, 0), atlas)
	plat_height := cfg.TextHeight + 2*1
	width := plat_text.BoundsOf(message).W()
	if width > cfg.ArenaWidth*0.6 {
		message = "[WALL Of TEXT]"
		width = plat_text.BoundsOf(message).W()
		plat_height = cfg.PushHeight
	}
	plat_text.Color = colours.PlatformText
	fmt.Fprintln(plat_text, message)
	plat_width := width + 2*5

	plat_sprite := solid_rect_sprite(pixel.Rect{Min: pixel.V(0, 0), Max: pixel.V(plat_width, plat_height)}, colours.Platform)

	left := rand.Float64() * (cfg.ArenaWidth - plat_width)
	left = float64(int(left))

	return &platform{plat_sprite, plat_text,
		pixel.R(left, -plat_height, left+plat_width, 0),
		pixel.Vec{X: plat_width / 2, Y: plat_height / 2},             // sprites are drawn based on centre
		pixel.Vec{X: 5, Y: 1 + 2 + plat_height/2 - cfg.TextHeight/2}, // but text is drawn based off top-left corner!!  And that "2" make no sense,
		0,
	}
}

func (p *platform) Move(dx float64, dy float64) {
	p.rect = p.rect.Moved(pixel.V(dx, dy))
}

func (p *platform) Draw(target pixel.Target) {
	top_left := pixel.V(p.rect.Min.X, p.rect.Min.Y)

	p.sprite.Draw(target, pixel.IM.Moved(p.sprite_offset.Add(top_left)))
	p.text.Draw(target, pixel.IM.Moved(p.text_offset.Add(top_left)))
}

type dude struct {
	name           string
	name_text      *text.Text
	hitpoints_text *text.Text
	width, height  int
	x, y           float64 //bottom centre
	dx, dy         float64
	old_x, old_y   float64

	name_offset pixel.Vec

	hitpoints        float64
	cooldown_seconds float64

	teabag_cooldown float64
	teabagee        *corpse

	// TODO: mode?
}

func make_dude(name string) *dude {
	cfg, colour, atlas := get_config()

	dude_text := text.New(pixel.V(0, 0), atlas)
	dude_text.Color = colour.NameText
	fmt.Fprintln(dude_text, name)

	hp_text := text.New(pixel.V(0, 0), atlas)
	hp_text.Color = colour.HitpointsText

	dude_width := 20
	x, y := float64(dude_width)/2.0+rand.Float64()*(cfg.ArenaWidth-float64(dude_width)), cfg.ArenaHeight

	d := &dude{name, dude_text, hp_text,
		dude_width, 50,
		x, y, 0, 0, x, y,
		pixel.V(-0.5*dude_text.BoundsOf(name).W(), 50),
		cfg.StartingHitpoints, 0, 0, nil,
	}
	d.update_hp(0)
	return d
}

func (d *dude) Tick(seconds float64) {
	cfg, _, _ := get_config()

	d.old_x, d.old_y = d.x, d.y

	d.dy += cfg.Gravity * seconds
	d.x += d.dx * seconds
	d.y += d.dy * seconds

	// Collision with arena sides
	if (d.x < 0 && d.dx < 0) || (d.x > cfg.ArenaWidth && d.dx > 0) {
		d.dx = -cfg.DudeWallBounce * d.dx
	}

	// Collision with ground
	if d.y < 0 {
		d.y = 0
		d.dy = 0 // Todo: bounce?
	}

	d.teabag_cooldown -= seconds
	if d.teabag_cooldown < 0 {
		d.teabag_cooldown = 0
	}
	if d.dx == 0 && d.teabag_cooldown == 0 {
		d.dx = (cfg.MinWalkSpeed + (rand.Float64() * (cfg.MaxWalkSpeed - cfg.MinWalkSpeed))) * float64(rand.Intn(2)*2-1)
	}
}

func (d *dude) Draw(target pixel.Target) {
	cfg, _, _ := get_config()

	position := pixel.V(d.x, d.y)
	sprite := get_sprite(Dude)
	if d.teabag_cooldown > 0 {
		sprite = []*pixel.Sprite{sprite, get_sprite(DudeTeabag)}[int(5.0*d.teabag_cooldown/cfg.TeabagTime)%2]
	}
	height := sprite.Frame().H()

	d.name_text.Draw(target, pixel.IM.Moved(pixel.V(d.name_offset.X, height).Add(position)))
	sprite.Draw(target, pixel.IM.Moved(position.Add(pixel.V(0, height/2))))
	d.hitpoints_text.Draw(target, pixel.IM.Moved(position.Add(pixel.V(
		-0.5*d.hitpoints_text.BoundsOf(strconv.Itoa(int(d.hitpoints))).W(), height-15))))
}

func (d *dude) OldPos() (float64, float64) {
	return d.old_x, d.old_y
}

// update_hp increases a dude's HP by the specified amount (which can be negative)
// It also updates cached drawing data that depends on HP.
// This may create a corpse, which is simply returned (it's up to the caller to add the corpse to the world)
func (d *dude) update_hp(change float64) *corpse {
	old_hitpoints := d.hitpoints
	d.hitpoints += change
	d.hitpoints_text.Clear()
	fmt.Fprintln(d.hitpoints_text, strconv.Itoa(int(d.hitpoints)))

	if d.hitpoints < 0 && !(old_hitpoints < 0) {
		return make_corpse(d.name, d.x, d.y, d.dx, d.dy)
	}

	return nil
}

type corpse struct {
	name        string
	name_text   *text.Text
	name_offset pixel.Vec

	x, y         float64 //bottom centre
	dx, dy       float64
	old_x, old_y float64
}

func make_corpse(name string, x float64, y float64, dx float64, dy float64) *corpse {
	_, colour, atlas := get_config()

	name_text := text.New(pixel.V(0, 0), atlas)
	name_text.Color = colour.NameText
	fmt.Fprintln(name_text, name)

	return &corpse{name, name_text, pixel.V(-0.5*name_text.BoundsOf(name).W(), 30), x, y, dx, dy, x, y}
}

func (c *corpse) Draw(target pixel.Target) {
	position := pixel.V(c.x, c.y)

	c.name_text.Draw(target, pixel.IM.Moved(c.name_offset.Add(position)))
	get_sprite(Corpse).Draw(target, pixel.IM.Moved(position.Add(pixel.V(0, 10))))
}

func (c *corpse) Tick(seconds float64) {
	cfg, _, _ := get_config()

	c.old_x, c.old_y = c.x, c.y
	c.dy += cfg.Gravity * seconds

	c.x += c.dx * seconds
	c.y += c.dy * seconds

	// bounce (not quite elastically) of arena edges
	if (c.x < 0 && c.dx < 0) || (c.x > cfg.ArenaWidth && c.dx > 0) {
		c.dx = -cfg.CorpseWallBounce * c.dx
	}
	// ...or off the ground
	if c.y < 0 {
		c.y = 0
		if c.dy < 0 {
			c.dy = -cfg.CorpseBounciness * c.dy
		}
	}

	// Corpses can not walk, so there is drag.
	// TODO: this should really only apply when the corpse is sliding on a platform or on the ground
	c.dx *= math.Exp(-seconds / cfg.CorpseDrag)
}

func (c *corpse) OldPos() (float64, float64) {
	return c.old_x, c.old_y
}

type effect struct {
	text        string
	text_text   *text.Text
	text_offset pixel.Vec
	duration    float64
	age         float64

	x, y   float64 //bottom centre
	dx, dy float64
}

func make_effect(x float64, y float64, str string) *effect {
	cfg, colour, atlas := get_config()
	text_text := text.New(pixel.V(0, 0), atlas)
	text_text.Color = colour.Violence
	fmt.Fprintln(text_text, str)

	// Batman words served to conceal some truly atrocious fight choreograpy.  Since we are absolutely confident
	// in our totally awesome fight choreograpy, we spawn above the fighters (y=DudeHeight) for clear visibility.
	// Randomness of velocity improves clarity a little bit when there is a gang-teabagging.
	return &effect{str, text_text, pixel.V(-0.5*text_text.BoundsOf(str).W(), cfg.DudeHeight), 2, 0, x, y, rand.Float64()*60.0 - 30.0, rand.Float64()*40.0 + 30.0}
}

func (e *effect) Tick(seconds float64) {
	e.x += e.dx * seconds
	e.y += e.dy * seconds

	e.age += seconds
}

func (e *effect) Draw(target pixel.Target) {
	position := pixel.V(e.x, e.y)
	e.text_text.Draw(target, pixel.IM.Moved(position.Add(e.text_offset)))
}

func (e *effect) IsExpired() bool {
	return e.age > e.duration
}

func platform_processing(seconds float64, active_platforms []*platform, queued_platforms []*platform, pushing *bool, push_height *float64) ([]*platform, []*platform) {
	cfg, _, _ := get_config()

	// Platforms time out after a while
	if len(active_platforms) > 0 {
		active_platforms[0].age += seconds
		if active_platforms[0].age > cfg.MaxPlatformLife {
			active_platforms = active_platforms[1:]
		}
	}

	// New platforms wake up pushing
	if !*pushing && len(queued_platforms) > 0 {
		active_platforms = append(active_platforms, queued_platforms[0])
		for len(active_platforms) > cfg.MaxActivePlatforms {
			active_platforms = active_platforms[1:]
		}
		queued_platforms = queued_platforms[1:]

		*push_height = 0.0
		*pushing = true
	}

	if *pushing {
		// To reduce backlog, long queues increase pushing speed
		push_change := seconds * cfg.PushSpeed * float64(1+len(queued_platforms))
		*push_height += push_change
		if *push_height > cfg.PushHeight {
			push_change -= (*push_height - cfg.PushHeight)
			*push_height = cfg.PushHeight
			*pushing = false
		}

		for _, p := range active_platforms {
			p.Move(0, push_change)
		}
	}

	return active_platforms, queued_platforms
}

func dude_processing(seconds float64, dudes map[string]*dude) {
	for _, d := range dudes {
		d.Tick(seconds)
	}
}

func dude_on_platform_interactions(dudes map[string]*dude, platforms []*platform) {
	cfg, _, _ := get_config()
	for _, d := range dudes {
		_, old_y := d.OldPos()

		for _, plat := range platforms {
			if plat.rect.Min.X < d.x && d.x < plat.rect.Max.X &&
				d.y < plat.rect.Max.Y+1 && old_y > plat.rect.Min.Y-1 {
				if plat.rect.Max.Y-d.y < cfg.TextHeight/2 {
					// dude pushed up by platform
					d.dy = 0
					d.y = plat.rect.Max.Y
				} else {
					// platform is too high to jump onto, so bounce off it.
					// (realistically, only walls of text should do this)
					// Bounce of very slightly faster than we hit the wall
					// to ensure dudes don't get stuck inside.  Yee-ha.
					d.dx *= -1.01
				}
			}
		}
	}
}

func dude_on_dude_interactions(dudes map[string]*dude, corpses map[*corpse]bool, effects map[*effect]bool) {
	excitement := []string{"!", "!!", "!!!"}

	// TODO: parachuting dudes can't fight or be fought
	// TODO: dudes in cooldown can't fight

	// To avoid iteration rug-pulls, we'll add dead dudes to the morgue here
	// and remove them from the game after the main loop.
	morgue := []*dude{}

	for _, d1 := range dudes {
		for _, d2 := range dudes {
			if d1 == d2 {
				continue
			}

			// Must be close enough to fight
			if math.Abs(d1.x-d2.x) > 7 || math.Abs(d1.y-d2.y) > 1 {
				continue
			}

			// Rule 3:  If somebody dies, the fight is over (for them, at least)
			if d1.hitpoints < 0 || d2.hitpoints < 0 {
				continue
			}

			xdiff := d2.x - d1.x
			dxdiff := d2.dx - d1.dx
			if dxdiff*xdiff >= 0 {
				//They are moving apart
				continue
			}

			if d1.dx*d2.dx <= 0 {
				//Moving towards each other
				d1.dx, d2.dx = -0.9*d1.dx, -0.9*d2.dx
				d1.dy += 20
				d2.dy += 20
				// update_hp last so that corpses properly inherit position and velocity
				damage1, damage2 := math.Sqrt(d1.hitpoints), math.Sqrt(d2.hitpoints)
				// for simplicity, we always add the corpse (even if it's nil) and clean up the map at the end
				corpses[d1.update_hp(-damage2)] = true
				corpses[d2.update_hp(-damage1)] = true

				effects[make_effect((d1.x+d2.x)/2.0, (d1.y+d2.y)/2.0, batman_words.Get_word()+rand_from(excitement))] = true

				fmt.Println(d1.name, "hits", d2.name, "down to", d2.hitpoints)
				fmt.Println(d2.name, "hits", d1.name, "down to", d1.hitpoints)
			} else {
				//Backstab!
				stabber, victim := d1, d2
				if math.Abs(d2.dx) > math.Abs(d1.dx) {
					stabber, victim = d2, d1
				}

				// There is an element of cartoon physics here, but there is also an important
				// balance consideration.  Dudes get backstabbed when they are walking too slowly.
				// We don't want a permanently-slow-moving (and therefore, -backstab-receiving)
				// subclass of dude, so a backstabbee gets a generous "donation" of speed.
				ddx := (stabber.dx - victim.dx)
				victim.dx += 3.0 * ddx
				victim.dy += math.Abs(ddx)
				corpses[victim.update_hp(-2*math.Sqrt(stabber.hitpoints))] = true // Double damage!

				effects[make_effect((d1.x+d2.x)/2.0, (d1.y+d2.y)/2.0, batman_words.Get_word()+rand_from(excitement))] = true

				fmt.Println(stabber.name, "backstabs", victim.name, "down to", victim.hitpoints)
			}

			if d1.hitpoints < 0 {
				morgue = append(morgue, d1)
			}
			if d2.hitpoints < 0 {
				morgue = append(morgue, d2)
			}
		}
	}

	for _, d := range morgue {
		delete(dudes, d.name)
	}
	delete(corpses, nil)
}

func corpse_processing(seconds float64, corpses map[*corpse]bool) {
	for d := range corpses {
		d.Tick(seconds)
	}
}

func corpse_on_platform_interactions(corpses map[*corpse]bool, platforms []*platform) {
	cfg, _, _ := get_config()
	for c := range corpses {
		_, old_y := c.OldPos()

		// collision with platforms
		for _, plat := range platforms {
			if plat.rect.Min.X < c.x && c.x < plat.rect.Max.X &&
				c.y < plat.rect.Max.Y && old_y > plat.rect.Min.Y {
				if c.dy < 0 {
					c.dy = -cfg.CorpseBounciness * c.dy
				} else {
					c.dy = 0
				}
				c.y = plat.rect.Max.Y
			}
		}
	}
}

func dude_on_corpse_interactions(dudes map[string]*dude, corpses map[*corpse]bool, effects map[*effect]bool) {
	// There is one dude-corpse interaction: Teabagging!
	tea_words := []string{"YORKSHIRE", "SPIFF", "CHA", "EARL GREY, HOT", "ROSIE", "PG", "TETLEY"}
	excitement := []string{"!", "!!", "!!!"}
	cfg, _, _ := get_config()

	for _, d := range dudes {
		if d.teabagee != nil && d.teabag_cooldown == 0 {
			// teabagging complete
			d.update_hp(+cfg.TeabagHeal)
			delete(corpses, d.teabagee)
			d.teabagee = nil
		}
		if d.teabagee != nil {
			// still teabagging
			continue
		}
		for c := range corpses {
			//Close enough?
			if math.Abs(d.x-c.x) > 7 || math.Abs(d.y-c.y) > 1 {
				continue
			}

			// begin teabagging!
			d.teabag_cooldown = cfg.TeabagTime
			d.teabagee = c
			d.dx = 0
			c.dx = 0
			c.dy = 0

			effects[make_effect(d.x, d.y, rand_from(tea_words)+rand_from(excitement))] = true
			// Note: once teabagging starts, we let it finish even if the teabagger gets launched into orbit.
			// This is considered to be a feature, because it is funny.

			break // A dude can only teabag one corpse at once!
		}
	}
}

func effect_processing(seconds float64, effects map[*effect]bool) {
	morgue := []*effect{} // avoid delete-during-iteration rug-pulls

	for e := range effects {
		e.Tick(seconds)
		if e.IsExpired() {
			morgue = append(morgue, e)
		}
	}
	for _, e := range morgue {
		delete(effects, e)
	}
}
