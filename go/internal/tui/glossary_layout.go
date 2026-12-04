package tui

// glossLayout is how the glossary body shares its width between tree and cards; `v` and `V`
// step through the ring, as in lif. The glossary keeps its own ring, apart from the search layout.
type glossLayout int

const (
	glossTreeNarrow glossLayout = iota // tree as wide as the search results (splitWidths), cards wide
	glossCardsFull                     // cards at full width, no tree
	glossTreeWide                      // tree about 65 percent, cards narrow
	glossLayoutCount
)

// next is the layout after l in the ring, or before it when back.
func (l glossLayout) next(back bool) glossLayout {
	step := glossLayout(1)
	if back {
		step = glossLayoutCount - 1
	}
	return (l + step) % glossLayoutCount
}

// widths splits innerW cells into the outer widths of the tree pane (0: not shown) and the card pane.
func (l glossLayout) widths(innerW int) (treeW, cardsW int) {
	switch l {
	case glossCardsFull:
		return 0, innerW
	case glossTreeWide:
		treeW = innerW * 65 / 100
	default:
		return splitWidths(innerW)
	}
	treeW = min(max(treeW, 16), max(innerW-24, 1))
	return treeW, innerW - treeW
}
