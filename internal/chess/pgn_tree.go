package chess

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// TreeNode is one node in the lossless variation-tree codec. Node identity is the ply
// path plus the variation index; all annotations share the StudyArrow-like
// shape used by studies and the analysis board.
type TreeNode struct {
	NodeID     string          `json:"nodeId"`
	Ply        int             `json:"ply"`
	Variation  int             `json:"variation"`
	SAN        string          `json:"san"`
	Comment    string          `json:"comment,omitempty"`
	NAGs       []string        `json:"nags,omitempty"`
	Arrows     []TreeNodeArrow `json:"arrows,omitempty"`
	Highlights []string        `json:"highlights,omitempty"`
	Variations []*TreeNode     `json:"variations,omitempty"`
	// SideVariations are branching lines written in parentheses. They are
	// kept separate from the inline main-line continuation in Variations[0].
	SideVariations []*TreeNode `json:"sideVariations,omitempty"`
}

type TreeNodeArrow struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Color string `json:"color,omitempty"`
}

// AssignNodeIDs assigns immutable ply-path/variation identifiers in place.
// The main line has variation index 0; siblings are numbered by ordinal.
func AssignNodeIDs(nodes []*TreeNode, parentID string, startPly int) {
	for i, node := range nodes {
		if node == nil {
			continue
		}
		node.Variation = i
		node.Ply = startPly + 1
		if i == 0 {
			if parentID == "" {
				node.NodeID = strconv.Itoa(node.Ply)
			} else {
				node.NodeID = parentID + "." + strconv.Itoa(node.Ply)
			}
		} else {
			node.NodeID = parentID + "." + strconv.Itoa(i)
		}
		// The first variation is the inline main-line continuation and keeps
		// the main ply path; later variations branch from this node.
		for j, child := range node.Variations {
			if child == nil {
				continue
			}
			if j == 0 {
				AssignNodeIDs([]*TreeNode{child}, "", node.Ply)
			} else {
				AssignNodeIDs([]*TreeNode{child}, node.NodeID, node.Ply)
			}
		}
		for j, child := range node.SideVariations {
			if child == nil {
				continue
			}
			AssignNodeIDs([]*TreeNode{child}, node.NodeID+"."+strconv.Itoa(j+1), node.Ply)
		}
	}
}

var (
	pgnMoveNumberRE = regexp.MustCompile(`^\d+\.(\.\.)?$`)
	calAnnotationRE = regexp.MustCompile(`\[%cal ([a-h][1-8][a-h][1-8])\]`)
	cslAnnotationRE = regexp.MustCompile(`\[%csl ([^\]]+)\]`)
)

// maxPGNTreeDepth bounds variation nesting accepted by ParsePGNTree
// (MINIPRO-2). Deeper variations are skipped as a balanced group instead
// of recursing; the main line after the group is still parsed.
const maxPGNTreeDepth = 256

// ExportPGNTree serializes a tree with comments, NAGs, arrows and highlights.
// SAN output is standard English SAN, independent of UI language.
func ExportPGNTree(info PGNInfo, root []*TreeNode) string {
	AssignNodeIDs(root, "", 0)
	var out strings.Builder
	for _, tag := range [][2]string{
		{"Event", info.Event}, {"Site", info.Site}, {"Date", info.Date}, {"Round", info.Round},
		{"White", info.White}, {"Black", info.Black}, {"Result", info.Result},
	} {
		if tag[1] != "" {
			fmt.Fprintf(&out, "[%s \"%s\"]\n", tag[0], strings.ReplaceAll(tag[1], "\"", "\\\""))
		}
	}
	if info.FEN != "" {
		out.WriteString("[SetUp \"1\"]\n[FEN \"" + info.FEN + "\"]\n")
	}
	if info.Variant != "" {
		out.WriteString("[Variant \"" + info.Variant + "\"]\n")
	}
	fullMove := info.StartMove
	if fullMove < 1 {
		fullMove = 1
	}
	whiteToMove := !info.StartBlack
	if info.FEN != "" {
		fields := strings.Fields(info.FEN)
		if len(fields) > 1 && fields[1] == "b" {
			whiteToMove = false
		} else if len(fields) > 1 {
			whiteToMove = true
		}
	}
	body := writeTreeNodes(root, fullMove, whiteToMove)
	result := info.Result
	if result == "" {
		result = "*"
	}
	out.WriteString(strings.TrimSpace(body))
	out.WriteString(" " + result + "\n")
	return out.String()
}

func writeTreeNodes(nodes []*TreeNode, fullMove int, whiteToMove bool) string {
	var out strings.Builder
	for _, node := range nodes {
		if node == nil || node.SAN == "" {
			continue
		}
		if whiteToMove {
			fmt.Fprintf(&out, "%d. ", fullMove)
		} else {
			fmt.Fprintf(&out, "%d... ", fullMove)
			fullMove++
		}
		out.WriteString(node.SAN)
		for _, nag := range node.NAGs {
			out.WriteString(" " + nag)
		}
		if node.Comment != "" || len(node.Arrows) > 0 || len(node.Highlights) > 0 {
			parts := []string{}
			if node.Comment != "" {
				parts = append(parts, node.Comment)
			}
			for _, arrow := range node.Arrows {
				parts = append(parts, "[%cal "+arrow.From+arrow.To+"]")
			}
			if len(node.Highlights) > 0 {
				parts = append(parts, "[%csl "+strings.Join(node.Highlights, ",")+"]")
			}
			out.WriteString(" {" + strings.Join(parts, " ") + "}")
		}
		out.WriteString(" ")
		whiteToMove = !whiteToMove
		for _, side := range node.SideVariations {
			out.WriteString("(")
			out.WriteString(writeTreeNodes([]*TreeNode{side}, fullMove, whiteToMove))
			out.WriteString(") ")
		}
		if len(node.Variations) > 0 {
			out.WriteString(writeTreeNodes(node.Variations[0:1], fullMove, whiteToMove))
		}
	}
	return out.String()
}

// ParsePGNTree parses tags and movetext with comments, NAGs and annotations.
func ParsePGNTree(pgn string) (PGNInfo, []*TreeNode) {
	info := PGNInfo{Result: "*"}
	// The tree codec has no error return; oversized input yields an empty
	// tree instead of unbounded work (MINIPRO-2).
	if len(pgn) > maxPGNInputSize {
		return info, nil
	}
	pgn = strings.TrimPrefix(pgn, "\ufeff")
	movetext := []string{}
	for _, raw := range strings.Split(pgn, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "["):
			key, value := parsePGNTag(line)
			switch key {
			case "Event":
				info.Event = value
			case "Site":
				info.Site = value
			case "Date":
				info.Date = value
			case "Round":
				info.Round = value
			case "White":
				info.White = value
			case "Black":
				info.Black = value
			case "Result":
				info.Result = value
			case "FEN":
				info.FEN = value
			case "Variant":
				info.Variant = value
			case "ECO":
				info.ECO = value
			}
		case line != "":
			movetext = append(movetext, line)
		}
	}
	// Newlines are preserved so ';' line comments end at a line boundary.
	tokens := tokenizePGNTree(strings.Join(movetext, "\n"))
	parsedRoot, _ := parsePGNTreeTokens(tokens, 0, 1, true, 0)
	root := chainPGNNodes(parsedRoot)
	AssignNodeIDs(root, "", 0)
	return info, root
}

// chainPGNNodes turns the flat movetext list into a main-line chain: each
// node's first variation is its inline continuation, later variations are
// side lines. This makes nodeId equal to the ply path plus variation index.
func chainPGNNodes(nodes []*TreeNode) []*TreeNode {
	if len(nodes) == 0 {
		return nil
	}
	for i := 0; i < len(nodes)-1; i++ {
		continuation := []*TreeNode{nodes[i+1]}
		continuation = append(continuation, nodes[i].Variations...)
		nodes[i].Variations = continuation
	}
	return nodes[:1]
}

func parsePGNTag(line string) (string, string) {
	line = strings.TrimSuffix(strings.TrimSpace(line), "]")
	idx := strings.IndexByte(line, ' ')
	if idx < 0 {
		return "", ""
	}
	value := strings.TrimSpace(line[idx+1:])
	value = strings.TrimPrefix(value, "\"")
	value = strings.TrimSuffix(value, "\"")
	return line[1:idx], value
}

func tokenizePGNTree(s string) []string {
	var out []string
	var buf strings.Builder
	inComment := false
	inLineComment := false
	flush := func() {
		if v := strings.TrimSpace(buf.String()); v != "" {
			out = append(out, v)
		}
		buf.Reset()
	}
	for _, r := range s {
		if inComment {
			buf.WriteRune(r)
			if r == '}' {
				flush()
				inComment = false
			}
			continue
		}
		if inLineComment {
			if r == '\n' {
				inLineComment = false
			}
			continue
		}
		switch r {
		case '{':
			flush()
			buf.WriteRune(r)
			inComment = true
		case ';':
			// PGN line comment: discard through end of line; its words
			// must not become moves (MINIPRO-2).
			flush()
			inLineComment = true
		case '(', ')':
			flush()
			out = append(out, string(r))
		case ' ', '\t', '\n', '\r':
			flush()
		default:
			buf.WriteRune(r)
		}
	}
	flush()
	return out
}

func parsePGNTreeTokens(tokens []string, pos, fullMove int, whiteToMove bool, depth int) ([]*TreeNode, int) {
	nodes := []*TreeNode{}
	for pos < len(tokens) {
		tok := tokens[pos]
		switch {
		case tok == ")":
			if depth == 0 {
				// Stray closers left behind by a skipped over-deep
				// variation (or malformed input): consume and continue
				// so the main line after the group is still parsed.
				pos++
				continue
			}
			return nodes, pos
		case tok == "1-0" || tok == "0-1" || tok == "1/2-1/2" || tok == "*":
			return nodes, pos
		case tok == "(":
			if depth >= maxPGNTreeDepth {
				// Skip the balanced group iteratively instead of
				// recursing deeper (MINIPRO-2 hostile-input bound).
				nest := 0
				for pos < len(tokens) {
					if tokens[pos] == "(" {
						nest++
					} else if tokens[pos] == ")" {
						nest--
						if nest == 0 {
							pos++
							break
						}
					}
					pos++
				}
				continue
			}
			child, next := parsePGNTreeTokens(tokens, pos+1, fullMove, whiteToMove, depth+1)
			pos = next
			if len(nodes) > 0 {
				nodes[len(nodes)-1].SideVariations = append(nodes[len(nodes)-1].SideVariations, child...)
			}
			continue
		case strings.HasPrefix(tok, "{"):
			if len(nodes) > 0 {
				applyTreeNodeAnnotation(nodes[len(nodes)-1], strings.TrimSuffix(strings.TrimPrefix(tok, "{"), "}"))
			}
			pos++
			continue
		case strings.HasPrefix(tok, "$"):
			if len(nodes) > 0 {
				nodes[len(nodes)-1].NAGs = append(nodes[len(nodes)-1].NAGs, tok)
			}
			pos++
			continue
		case pgnMoveNumberRE.MatchString(tok):
			if n, err := strconv.Atoi(strings.TrimSuffix(tok, "...")); err == nil {
				fullMove = n
			}
			whiteToMove = !strings.Contains(tok, "...")
			pos++
			continue
		}
		nodes = append(nodes, &TreeNode{SAN: tok})
		pos++
		whiteToMove = !whiteToMove
		if !whiteToMove {
			fullMove++
		}
	}
	return nodes, pos
}

func applyTreeNodeAnnotation(node *TreeNode, text string) {
	cal := calAnnotationRE.FindAllStringSubmatch(text, -1)
	for _, match := range cal {
		node.Arrows = append(node.Arrows, TreeNodeArrow{From: match[1][:2], To: match[1][2:4]})
	}
	csl := cslAnnotationRE.FindAllStringSubmatch(text, -1)
	for _, match := range csl {
		node.Highlights = append(node.Highlights, strings.Split(match[1], ",")...)
	}
	comment := calAnnotationRE.ReplaceAllString(text, "")
	comment = cslAnnotationRE.ReplaceAllString(comment, "")
	node.Comment = strings.TrimSpace(comment)
}
