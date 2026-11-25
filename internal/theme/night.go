package theme

// night is the night of each colour the desk and the shared Platinum
// blocks are written in, by the job it does (the kinds are in theme.go).
// The palette keeps Platinum's bevels, lit from the top left, on darker
// greys: the desktop's tile dimmed, a window #3b3b3b, a button, a strip
// and a dialog #4a4a4a, the white frame #1c1c1c, text #e2e2e2, a link
// #a9a9ff, a bevel's lit edge #6c6c6c, outlines black. A button held
// down (-p) is darker than its strip. What is a picture keeps the day:
// the coloured accents map to themselves.
var night = map[string]string{
	"b-000": "#000", "b-10120f": "#10120f", "b-262626": "#e2e2e2", "b-262626-p": "#e2e2e2", "b-333": "#111",
	"b-339": "#3d3dad", "b-339-p": "#3d3dad", "b-404040": "#161616", "b-4a9e4a": "#4a9e4a", "b-666": "#202020",
	"b-666-p": "#202020", "b-66c": "#7b7bd6", "b-6b6b9f": "#2e2e4d", "b-777": "#1e1e1e", "b-808080": "#222",
	"b-888": "#242424", "b-888-p": "#242424", "b-999": "#555", "b-99f": "#6a6ad8", "b-a02525": "#8a1f1f",
	"b-a33": "#a33", "b-aaa": "#2a2a2a", "b-adadad": "#171717", "b-b3b3b3": "#1a1a1a", "b-b8b8b0": "#555",
	"b-bbb": "#333", "b-c0c0c0": "#444", "b-c33": "#b93131", "b-c84a3a": "#c84a3a", "b-ccc": "#3b3b3b",
	"b-ccf": "#30305c", "b-ddd": "#4a4a4a", "b-ddd-p": "#4a4a4a", "b-dfe3f5": "#2a2a44", "b-e2f2e0": "#1f3320",
	"b-e4e4e4": "#2b2b2b", "b-e6e6e6": "#333", "b-e6e6f5": "#d0d0e0", "b-eaf2fc": "#262a3a", "b-eee": "#2b2b2b",
	"b-efefea": "#2b2b2b", "b-f4f4ef": "#232323", "b-f4f4ff": "#26263d", "b-f6dddd": "#3a2020",
	"b-f6f6f6": "#232323", "b-f7ecd2": "#3a3018", "b-f90": "#ff9900", "b-fcc": "#5a2a2a", "b-ff6": "#6a6400",
	"b-ff9": "#4a4520", "b-ffc": "#454020", "b-fff": "#1c1c1c", "b-ffffc9": "#3b381c",
	"b-rgba-0-0-0-03": "rgba(255,255,255,.035)", "b-rgba-0-0-0-12": "rgba(0,0,0,.45)",
	"b-rgba-0-0-0-15": "rgba(0,0,0,.5)", "b-rgba-255-221-0-35": "rgba(255,221,0,.22)",
	"b-rgba-51-51-153-00": "rgba(51,51,153,0)", "b-rgba-51-51-153-30": "rgba(130,130,255,.3)", "f-000": "#e2e2e2",
	"f-1f7a3a": "#5fcf85", "f-222": "#000", "f-262626": "#e2e2e2", "f-262626-p": "#e2e2e2", "f-336-p": "#6a6ad0",
	"f-339": "#a9a9ff", "f-339-p": "#3d3dad", "f-444": "#111", "f-444-p": "#999", "f-555": "#1a1a1a",
	"f-555-p": "#777", "f-66511a": "#66511a", "f-66511a-p": "#66511a", "f-666": "#202020", "f-666-p": "#202020",
	"f-7f7f7f": "#2a2a2a", "f-888": "#666", "f-997a1f": "#997a1f", "f-997a1f-p": "#997a1f", "f-999": "#6a6a6a",
	"f-999-p": "#5a5a5a", "f-c93": "#cc9933", "f-ca4": "#ccaa44", "f-ca4-p": "#ccaa44", "f-ccc": "#444",
	"f-ccf": "#ccccff", "f-ddd": "#3a3a3a", "f-fc3": "#ffcc33", "f-fff": "#1c1c1c", "f-fff-glint": "#fff",
	"f-fff-p": "#fff", "g-005": "#000055", "g-262626": "#a0a0a0", "g-339": "#333399", "g-353535cc": "#00000099",
	"g-66c": "#6666cc", "g-777": "#131313", "g-888": "#1a1a1a", "g-99f": "#9999ff", "g-9a9a9a": "#262626",
	"g-9c9c9ccc": "#3a3a3a99", "g-aaa": "#262626", "g-bbb": "#2c2c2c", "g-c33": "#c33", "g-ccc": "#3b3b3b",
	"g-ccf": "#ccccff", "g-ddd": "#444", "g-eee": "#eeeeee", "g-f1f1f1": "#6e6e6e", "g-f66": "#a33",
	"g-f99": "#733", "g-fff": "#636363", "g-rgba-255-255-255-00": "rgba(255,255,255,0)",
	"g-rgba-255-255-255-85": "rgba(255,255,255,.25)", "l-000": "#000", "l-111": "#000", "l-1e601e": "#4fa35a",
	"l-262626": "#000", "l-262626-p": "#000", "l-2f7d33": "#4fa35a", "l-333": "#000", "l-339": "#a9a9ff",
	"l-339-p": "#a9a9ff", "l-404040": "#0a0a0a", "l-555": "#000", "l-666": "#0a0a0a", "l-66c": "#2a2a5a",
	"l-777": "#191919", "l-7a1010": "#c96a6a", "l-808078": "#777", "l-808080": "#3a3a3a", "l-888": "#5c5c5c",
	"l-999": "#5c5c5c", "l-999-etch": "#262626", "l-9999fe": "#9999fe", "l-99c": "#55558a", "l-99f": "#5a5ab0",
	"l-a0a0a0": "#2a2a2a", "l-a33": "#c96a6a", "l-aaa": "#2c2c2c", "l-b07d18": "#c9a04a", "l-b33": "#ff8a80",
	"l-bbb": "#4c4c4c", "l-c0c0c0": "#222", "l-c33": "#ff8a80", "l-ccc": "#3b3b3b", "l-ccf": "#7a7ad0",
	"l-ddd": "#343434", "l-e4e4e4": "#2a2a2a", "l-e88": "#a04a44", "l-eee": "#2a2a2a", "l-efefef": "#2a2a2a",
	"l-f99": "#733", "l-fc0": "#ffcc00", "l-fff": "#6c6c6c", "l-fff-etch": "#646464",
	"l-rgba-0-0-0-50": "rgba(0,0,0,.6)", "l-rgba-51-51-153-00": "rgba(51,51,153,0)", "s-000": "#000",
	"s-000-p": "#000", "s-262626": "#000", "s-333": "#000", "s-339": "#8f8fff", "s-339-p": "#20204a",
	"s-444": "#0c0c0c", "s-444-p": "#0c0c0c", "s-555": "#161616", "s-555-p": "#161616", "s-666-p": "#101010",
	"s-66c": "#33337a", "s-777": "#191919", "s-777-p": "#2e2e2e", "s-808080": "#191919", "s-888": "#141414",
	"s-888-p": "#3c3c3c", "s-911": "#5e0b0b", "s-911-p": "#5e0b0b", "s-999": "#191919", "s-999-p": "#323232",
	"s-99c": "#55558a", "s-99f-p": "#5a5ab0", "s-aaa": "#2c2c2c", "s-aaa-p": "#404040", "s-bbb": "#2c2c2c",
	"s-ccc": "#3b3b3b", "s-ccf": "#8080e0", "s-ddd": "#4a4a4a", "s-ddd-p": "#4a4a4a", "s-e88": "#e08a8a",
	"s-e88-p": "#c06a6a", "s-fff": "#6c6c6c", "s-fff-p": "#6c6c6c", "s-rgba-0-0-0-15": "rgba(0,0,0,.5)",
	"s-rgba-0-0-0-25": "rgba(0,0,0,.55)", "s-rgba-255-255-255-50": "rgba(255,255,255,.1)",
	"s-rgba-255-255-255-60": "rgba(255,255,255,.14)", "s-rgba-38-38-38-85": "rgba(0,0,0,.9)", "t-000": "#e2e2e2",
	"t-1d5a22": "#7fd08a", "t-1f7a3a": "#5fcf85", "t-202a87": "#a9a9ff", "t-222": "#d6d6d6", "t-262626": "#e2e2e2",
	"t-262626-p": "#e2e2e2", "t-333": "#cdcdcd", "t-339": "#a9a9ff", "t-444": "#c4c4c4", "t-555": "#b4b4b4",
	"t-666": "#a2a2a2", "t-6b6b6b": "#a2a2a2", "t-6e4d05": "#e0b860", "t-777": "#9e9e9e", "t-7a1010": "#ff9c94",
	"t-7a4b00": "#d8a850", "t-808080": "#949494", "t-888": "#8a8a8a", "t-911": "#ff8a80", "t-999": "#909090",
	"t-999-p": "#7e7e7e", "t-a02525": "#ff8a80", "t-a33": "#ff8a80", "t-aaa": "#707070", "t-b01c1c": "#ff8a80",
	"t-b33": "#ff8a80", "t-c33": "#ff8a80", "t-cfe3cf": "#cfe3cf", "t-ddd": "#ddd", "t-e88": "#ff8a80",
	"t-f90": "#ff9900", "t-fff": "#fff", "t-fff-p": "#fff",
	// the Control Strip's tab held down, and the close box under a press
	"f-222-p": "#000", "f-7f7f7f-p": "#2a2a2a", "g-rgba-156-156-156-80": "#3a3a3a99", "g-rgba-53-53-53-80": "#00000099",
	// a window's grow box: the window's grey, its lit lines and its shadows
	"f-ccc-grow": "#3b3b3b", "f-fff-grow": "#6c6c6c", "f-777-grow": "#191919", "f-aaa-grow": "#2c2c2c",
	// the Control Strip's scroll arrows
	"f-555-well": "#aaa", "f-ddd-well": "#444",
	// the disclosure triangle: its outline the text's light, as on #1c1c1c
	// black is lost; its lavender the scroll box's graphite (boxNight); its
	// two-step shadow darker than the frame it falls on. Pressed, the body
	// (#333366 by day) and the shadow (#444, #555) go darker still
	"f-000-tri": "#e2e2e2", "f-ccf-tri": "#7a7a7a", "f-99f-tri": "#5c5c5c", "f-66c-tri": "#3c3c3c",
	"f-888-tri": "#0c0c0c", "f-bbb-tri": "#141414", "f-336-tri": "#262626", "f-444-tri": "#000",
	"f-555-tri": "#060606",
	// the combo button's separator under a pressed arrow part
	"l-444": "#0c0c0c",
	// a lamp keeps its colour: a session that is live, a state's dot, and
	// the hollow one drawn in its colour, a session waiting on subagents
	"b-1f9e33": "#1f9e33", "t-1f9e33": "#1f9e33",
	// a groove written with greys the menu's line is not: shadow over light
	"l-888-etch": "#262626", "l-808080-etch": "#262626",
	// white on a ground of ink: the ink is light by night, so this is the frame's dark
	"t-fff-ink": "#1c1c1c", "f-fff-ink": "#1c1c1c",
	// a white box that floats over the page, as a menu does
	"b-fff-float": "#2b2b2b",
	// a bevel drawn with borders (border-color: #fff #999 #999 #fff): its shadow edge
	"l-999-bevel": "#191919",
	// a note by night: dark paper and the yellow as its ink (a toast, a notice)
	"b-ffffc9-note": "#1f1e0f", "b-ff9-note": "#1f1e0f", "t-000-note": "#f4ef98",
	// a notice's close box and collapse box: the ring, the bevel, the face's
	// ramp (#999 to #fff) and the well of a pressed one (#444 to #bbb), one ramp
	"f-222-note": "#000", "f-444-note": "#0c0c0c", "f-555-note": "#111", "f-666-note": "#161616",
	"f-777-note": "#1c1c1c", "f-888-note": "#222", "f-999-note": "#303030", "f-aaa-note": "#3c3c3c",
	"f-bbb-note": "#464646", "f-ccc-note": "#505050", "f-ddd-note": "#5e5e5e", "f-eee-note": "#686868",
	"f-fff-note": "#6c6c6c",
	// a scroll box (boxNight, below): its lit edge, body, dark edge and, for a dragged box, one step more
	"g-ccf-box": "#7a7a7a", "g-99f-box": "#5c5c5c", "g-66c-box": "#3c3c3c", "g-339-box": "#1c1c1c",
	"s-ccf-box": "#7a7a7a", "s-99f-box": "#5c5c5c", "s-66c-box": "#3c3c3c", "s-339-box": "#1c1c1c",
	"l-ccf-box": "#7a7a7a", "l-99f-box": "#5c5c5c", "l-66c-box": "#3c3c3c", "l-339-box": "#1c1c1c",
}

// boxNight is the scroll box by night, a step of Platinum's lavender
// ramp to its night: the ridge's tip #eee, the lit edge #ccf, the body
// #99f, the dark edge #66c, the ridge's shadow #339, and #006 for a
// dragged box, which Mac OS 9 draws one step down. By night the ramp is
// graphite, no colour: Livid's pick of five (hub 699ce8ab, "E"; the kit
// is ~/tools/exe-scrollbar-night). Until then the body kept the day's
// #9999ff while its ridges and end lines were dark, and the box was the
// brightest thing in a dark window. The table's -box keys say the same
// for the box's gradient, caps and end lines; a test holds the two
// together.
var boxNight = map[string]string{"eee": "9a9a9a", "ccf": "7a7a7a", "99f": "5c5c5c", "66c": "3c3c3c", "339": "1c1c1c", "006": "0c0c0c"}
