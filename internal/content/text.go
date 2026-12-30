package content

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

var spaces = regexp.MustCompile(`[\s\x{a0}]+`)

// Text turns the HTML of a lesson into text for AI assistants. Headings, lists, links and
// pictures stay visible, in the way of Markdown.
func Text(s string) string {
	z := html.NewTokenizer(strings.NewReader(s))
	var out []byte
	var lists []int // The next number of every open list, or 0 for one with bullets.
	var link string
	pre := false
	// What follows the mark of a list item or a quote stays on its line.
	marked := false
	mark := func(s string) { out, marked = append(out, s...), true }
	// end makes sure that at least so many line breaks follow what came before.
	end := func(breaks int) {
		if marked {
			return
		}
		out = bytes.TrimRight(out, " ")
		if there := len(out) - len(bytes.TrimRight(out, "\n")); len(out) > 0 && there < breaks {
			out = append(out, strings.Repeat("\n", breaks-there)...)
		}
	}
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			return strings.TrimSpace(string(out))
		}
		t := z.Token()
		if kind == html.TextToken {
			text := t.Data
			if !pre {
				text = spaces.ReplaceAllString(text, " ")
				if len(out) == 0 || out[len(out)-1] == '\n' || out[len(out)-1] == ' ' {
					text = strings.TrimPrefix(text, " ")
				}
			}
			if text != "" {
				out, marked = append(out, text...), false
			}
			continue
		}
		opens := kind != html.EndTagToken
		between := 2
		if len(lists) > 0 {
			between = 1
		}
		switch t.Data {
		case "p":
			end(between)
		case "br":
			out = append(bytes.TrimRight(out, " "), '\n')
		case "hr":
			end(2)
			out = append(out, "---\n\n"...)
		case "h2", "h3", "h4":
			end(2)
			if opens {
				mark(strings.Repeat("#", int(t.Data[1]-'0')) + " ")
			}
		case "blockquote":
			end(2)
			if opens {
				mark("> ")
			}
		case "pre":
			pre = opens
			if opens {
				end(2)
				out = append(out, "```\n"...)
			} else {
				end(1)
				out = append(out, "```\n\n"...)
			}
		case "ul", "ol":
			if opens {
				marked = false
				end(between)
				lists = append(lists, strings.Count(t.Data, "ol"))
			} else if lists = lists[:max(0, len(lists)-1)]; len(lists) == 0 {
				end(2)
			}
		case "li":
			marked = false
			end(1)
			if n := len(lists) - 1; opens && n >= 0 {
				out = append(out, strings.Repeat("  ", n)...)
				if lists[n] > 0 {
					mark(strconv.Itoa(lists[n]) + ". ")
					lists[n]++
				} else {
					mark("- ")
				}
			}
		case "a":
			if opens {
				link = attribute(t, "href")
			} else if link != "" && !bytes.HasSuffix(out, []byte(link)) {
				out = append(out, " ("+link+")"...)
			}
		case "img":
			if alt := attribute(t, "alt"); alt != "" {
				out, marked = append(out, "[Picture: "+alt+"]"...), false
			}
		}
	}
}

func attribute(t html.Token, name string) string {
	for _, a := range t.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}
