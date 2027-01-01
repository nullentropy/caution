package caution

import (
	"maps"
	"slices"
	"strings"

	"github.com/nullentropy/caution/internal/clog"
	"github.com/nullentropy/caution/wire"
)

type nodeKind struct {
	typ   wire.Type
	takes map[string]bool
	owned map[string]bool
	gated map[string]string
	cap   string
}

var kinds []*nodeKind

func kind(typ wire.Type, takes map[string]bool) *nodeKind {
	k := &nodeKind{typ: typ, takes: takes}
	kinds = append(kinds, k)
	return k
}

func handler(ev wire.Event) string { return "on:" + string(ev) }

func keys(base map[string]bool, ks ...string) map[string]bool {
	m := maps.Clone(base)
	for _, k := range ks {
		m[k] = true
	}
	return m
}

var anyNode = keys(map[string]bool{},
	wire.PropFrame, wire.PropAnchor, wire.PropDock, wire.PropGrow, wire.PropFixed, wire.PropEffect, wire.PropBackdropBlur,
	wire.PropWindowDrag, wire.PropHidden, wire.PropSpan, wire.PropWidth, wire.PropHeight, wire.PropClips, wire.PropNoFade,
	wire.PropFadeIn, wire.PropFadeOut, wire.PropSlideIn, wire.PropSlideOut, wire.PropTip, wire.PropMouseCursor,
	wire.PropSound, wire.PropContext, wire.PropPopMenu, wire.PropSelectionContext, wire.PropOn, wire.PropDisabled,
	handler(wire.EvContext), handler(wire.EvPopMenu), handler(wire.EvSelContext))

var clickable = keys(anyNode, handler(wire.EvClick))

var textKeys = keys(clickable, wire.PropRadius, wire.PropValue, wire.PropPlaceholder, wire.PropFontSize, wire.PropMono,
	wire.PropFont, wire.PropSecret, wire.PropNavKeys, wire.PropDebounce, handler(wire.EvInput), handler(wire.EvCommit),
	handler(wire.EvSubmit), handler(wire.EvLargePaste), handler(wire.EvNav), handler(wire.EvDismiss), handler(wire.EvTab))

var choiceKeys = keys(clickable, wire.PropOptions, wire.PropSelected, handler(wire.EvSelect))

var tableKeys = keys(clickable, wire.PropColumns, wire.PropRowCount, wire.PropRowHeight, wire.PropSortBy,
	wire.PropSelected, wire.PropRowKey, wire.PropSelectedKey, handler(wire.EvVisibleRange),
	handler(wire.EvSort), handler(wire.EvRowSelect), handler(wire.EvRowActivate), handler(wire.EvToggle), handler(wire.EvCellActivate),
	handler(wire.EvColResize))

var stackKeys = keys(clickable, wire.PropPad, wire.PropGap, wire.PropAlign)

var (
	kPanel = kind(wire.Panel, keys(clickable, wire.PropBg, wire.PropBorder, wire.PropRadius, wire.PropShadow))
	kLabel = kind(wire.Label, keys(clickable, wire.PropText, wire.PropFontSize, wire.PropWeight, wire.PropItalic,
		wire.PropMono, wire.PropFont, wire.PropColor, wire.PropSelectable, wire.PropWrap))
	kRichText = kind(wire.RichText, keys(clickable, wire.PropSpans, wire.PropFontSize, wire.PropFont, wire.PropColor,
		wire.PropSelectable, wire.PropClickThrough, wire.PropSingleLine, handler(wire.EvSpanClick)))
	kButton = kind(wire.Button, keys(clickable, wire.PropLabel, wire.PropPrimary, wire.PropDefault,
		wire.PropRadius, wire.PropIcon, wire.PropColor))
	kCheckbox  = kind(wire.Checkbox, keys(clickable, wire.PropLabel, wire.PropChecked, handler(wire.EvToggle)))
	kTextField = kind(wire.TextField, textKeys)
	kTextArea  = kind(wire.TextArea, keys(textKeys, wire.PropRows, wire.PropMaxRows, wire.PropEnterSends,
		handler(wire.EvHeight)))
	kVStack = kind(wire.VStack, stackKeys)
	kHStack = kind(wire.HStack, stackKeys)
	kFlow   = kind(wire.Flow, keys(stackKeys, wire.PropRowGap))
	kDock   = kind(wire.Dock, keys(clickable, wire.PropPad, wire.PropGap))
	kScroll = kind(wire.Scroll, keys(anyNode, wire.PropInsetBottom, wire.PropStickBottom))
	kGrid   = kind(wire.Grid, keys(clickable, wire.PropColumns, wire.PropColGap, wire.PropRowGap))
	kSplit  = kind(wire.Split, keys(anyNode, wire.PropAxis, wire.PropPos, wire.PropPinEnd, wire.PropMin,
		handler(wire.EvSplitResize)))
	kTable    = kind(wire.Table, tableKeys)
	kTree     = kind(wire.Tree, tableKeys)
	kSelect   = kind(wire.Select, choiceKeys)
	kRadio    = kind(wire.Radio, choiceKeys)
	kTabs     = kind(wire.Tabs, choiceKeys)
	kProgress = kind(wire.Progress, keys(clickable, wire.PropValue))
	kSlider   = kind(wire.Slider, keys(clickable, wire.PropMin, wire.PropMax, wire.PropStep, wire.PropValue,
		handler(wire.EvInput), handler(wire.EvCommit)))
	kDialog = kind(wire.Dialog, keys(clickable, wire.PropTitle, wire.PropCardSize, handler(wire.EvDismiss)))
	kImage  = kind(wire.Image, keys(clickable, wire.PropSrc, wire.PropFit, wire.PropRadius, wire.PropAlt))
	kShader = kind(wire.Shader, keys(clickable, wire.PropFrag, wire.PropUniforms, wire.PropArrays,
		wire.PropAnimate))
	kGlass = kind(wire.Glass, keys(clickable, wire.PropHoverFill, handler(wire.EvPick), handler(wire.EvDrag),
		handler(wire.EvDrop), handler(wire.EvWheel), handler(wire.EvRPick), handler(wire.EvRDrag),
		handler(wire.EvRDrop)))
	kVeil     = kind(wire.Veil, keys(anyNode, handler(wire.EvDismiss)))
	kTermGrid = kind(wire.TermGrid, keys(clickable, wire.PropFontSize, wire.PropFont, wire.PropPad,
		wire.PropFg, wire.PropBg, wire.PropCursor, handler(wire.EvTermInput),
		handler(wire.EvTermFocus), handler(wire.EvTermMouse), handler(wire.EvGridSize)))
)

func (n *Base) check(k string) {
	if n.kind.takes[k] || n.kind == kTermGrid && strings.HasPrefix(k, wire.PropLinePrefix) {
		return
	}
	clog.WarnOnce([2]string{string(n.kind.typ), k}, "caution: %s", misuse(n.kind.typ, k))
}

func misuse(typ wire.Type, k string) string {
	var by []string
	for _, kd := range kinds {
		if kd.takes[k] {
			by = append(by, string(kd.typ))
		}
	}
	slices.Sort(by)
	where := "no node type takes it"
	if len(by) > 0 {
		where = strings.Join(by, ", ") + " take it"
	}
	if ev, ok := strings.CutPrefix(k, "on:"); ok {
		return "a " + ev + " handler never fires on a " + string(typ) + " node; " + where
	}
	return "prop " + k + " does nothing on a " + string(typ) + " node; " + where
}
