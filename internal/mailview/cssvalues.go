package mailview

import (
	"regexp"
	"strings"
)

type cssValidator func(string) bool

var (
	absoluteLength = regexp.MustCompile(`(?i)^(?:0|(?:[0-9]{1,5}(?:\.[0-9]{1,4})?|\.[0-9]{1,4})(?:px|em|rem|ex|ch|pt|pc|cm|mm|in|%))$`)
	unitless       = regexp.MustCompile(`^(?:[0-9]{1,3}(?:\.[0-9]{1,4})?|\.[0-9]{1,4})$`)
	hexColor       = regexp.MustCompile(`(?i)^#(?:[0-9a-f]{3}|[0-9a-f]{4}|[0-9a-f]{6}|[0-9a-f]{8})$`)
	colorFunction  = regexp.MustCompile(`(?i)^(?:(?:rgb|hsl)a?)\([0-9,.% /+\-]{1,100}\)$`)
	fontList       = regexp.MustCompile(`^(?:(?:[\pL\pN _-]+|"[\pL\pN _-]+"|'[\pL\pN _-]+')(?: *, *(?:[\pL\pN _-]+|"[\pL\pN _-]+"|'[\pL\pN _-]+'))*)$`)
	namedColor     = cssOneOf("transparent currentcolor aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond blue blueviolet brown burlywood cadetblue chartreuse chocolate coral cornflowerblue cornsilk crimson cyan darkblue darkcyan darkgoldenrod darkgray darkgrey darkgreen darkkhaki darkmagenta darkolivegreen darkorange darkorchid darkred darksalmon darkseagreen darkslateblue darkslategray darkslategrey darkturquoise darkviolet deeppink deepskyblue dimgray dimgrey dodgerblue firebrick floralwhite forestgreen fuchsia gainsboro ghostwhite gold goldenrod gray grey green greenyellow honeydew hotpink indianred indigo ivory khaki lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral lightcyan lightgoldenrodyellow lightgray lightgrey lightgreen lightpink lightsalmon lightseagreen lightskyblue lightslategray lightslategrey lightsteelblue lightyellow lime limegreen linen magenta maroon mediumaquamarine mediumblue mediumorchid mediumpurple mediumseagreen mediumslateblue mediumspringgreen mediumturquoise mediumvioletred midnightblue mintcream mistyrose moccasin navajowhite navy oldlace olive olivedrab orange orangered orchid palegoldenrod palegreen paleturquoise palevioletred papayawhip peachpuff peru pink plum powderblue purple rebeccapurple red rosybrown royalblue saddlebrown salmon sandybrown seagreen seashell sienna silver skyblue slateblue slategray slategrey snow springgreen steelblue tan teal thistle tomato turquoise violet wheat white whitesmoke yellow yellowgreen")
	cssStyles      = styleValidators()
)

func cssOneOf(words string) cssValidator {
	allowed := make(map[string]bool)
	for _, word := range strings.Fields(words) {
		allowed[word] = true
	}
	return func(s string) bool { return allowed[strings.ToLower(s)] }
}
func colorValue(s string) bool {
	return hexColor.MatchString(s) || namedColor(s) || colorFunction.MatchString(s)
}
func length(s string) bool       { return absoluteLength.MatchString(s) }
func signedLength(s string) bool { return length(strings.TrimPrefix(s, "-")) }
func lengthOrAuto(s string) bool { return s == "auto" || length(s) }
func oneTo(n int, check cssValidator) cssValidator {
	return func(s string) bool {
		vals := strings.Fields(s)
		if len(vals) == 0 || len(vals) > n {
			return false
		}
		for _, v := range vals {
			if !check(v) {
				return false
			}
		}
		return true
	}
}
func styleValidators() map[string]cssValidator {
	fontSize := cssOneOf("xx-small x-small small medium large x-large xx-large smaller larger")
	vertical := cssOneOf("baseline sub super top text-top middle bottom text-bottom")
	borderStyle := cssOneOf("none hidden dotted dashed solid double groove ridge inset outset")
	borderWidth := func(s string) bool { return length(s) || s == "thin" || s == "medium" || s == "thick" }
	// 边框缩写按顶层空格拆分，RGB/HSL 中的空格不分割颜色。
	border := func(s string) bool {
		seen := map[int]bool{}
		for _, p := range strings.FieldsFunc(s, cssTopLevelSpaces()) {
			kind := 0
			switch {
			case borderWidth(p):
				kind = 1
			case borderStyle(p):
				kind = 2
			case colorValue(p):
				kind = 3
			default:
				return false
			}
			if seen[kind] {
				return false
			}
			seen[kind] = true
		}
		return len(seen) > 0
	}
	margin := func(s string) bool { return s == "auto" || signedLength(s) }
	rules := map[string]cssValidator{
		"color": colorValue, "background-color": colorValue, "background": colorValue,
		"font-family": fontList.MatchString, "font-size": func(s string) bool { return length(s) || fontSize(s) },
		"font-style": cssOneOf("normal italic oblique"), "font-weight": cssOneOf("normal bold bolder lighter 100 200 300 400 500 600 700 800 900"),
		"line-height": func(s string) bool { return s == "normal" || length(s) || unitless.MatchString(s) },
		"text-align":  cssOneOf("left right center justify start end"), "text-decoration": oneTo(3, cssOneOf("none underline overline line-through")),
		"vertical-align": func(s string) bool { return signedLength(s) || vertical(s) },
		"white-space":    cssOneOf("normal nowrap pre pre-wrap pre-line break-spaces"),
		"padding":        oneTo(4, length), "margin": oneTo(4, margin),
		"width": lengthOrAuto, "height": lengthOrAuto, "max-width": lengthOrAuto, "min-width": lengthOrAuto, "max-height": lengthOrAuto, "min-height": lengthOrAuto,
		"box-sizing": cssOneOf("content-box border-box"), "display": cssOneOf("block inline inline-block table table-row table-cell none flex inline-flex list-item"),
		"border": border, "border-color": colorValue, "border-width": oneTo(4, borderWidth), "border-style": oneTo(4, borderStyle),
		"border-radius": func(s string) bool {
			a, b, ok := strings.Cut(s, "/")
			valid := oneTo(4, length)
			return valid(a) && (!ok || valid(b))
		},
		"letter-spacing": func(s string) bool { return s == "normal" || signedLength(s) }, "word-spacing": func(s string) bool { return s == "normal" || signedLength(s) },
		"text-indent": signedLength, "text-transform": cssOneOf("none capitalize uppercase lowercase full-width full-size-kana"),
		"word-break": cssOneOf("normal break-all keep-all break-word"), "overflow-wrap": cssOneOf("normal break-word anywhere"), "direction": cssOneOf("ltr rtl"),
		"border-collapse": cssOneOf("collapse separate"), "border-spacing": oneTo(2, length), "table-layout": cssOneOf("auto fixed"),
		"list-style-type": cssOneOf("none disc circle square decimal decimal-leading-zero lower-roman upper-roman lower-alpha upper-alpha lower-latin upper-latin lower-greek cjk-ideographic"),
	}
	for _, side := range []string{"top", "right", "bottom", "left"} {
		rules["padding-"+side], rules["margin-"+side] = length, margin
		key := "border-" + side
		rules[key], rules[key+"-color"], rules[key+"-width"], rules[key+"-style"] = border, colorValue, borderWidth, borderStyle
	}
	return rules
}

// 保留颜色函数参数内空白；调用方已禁止嵌套或其他函数。
func cssTopLevelSpaces() func(rune) bool {
	depth := 0
	return func(r rune) bool {
		if r == '(' {
			depth++
		} else if r == ')' {
			depth--
		}
		return depth == 0 && (r == ' ' || r == '\t' || r == '\n' || r == '\r')
	}
}
