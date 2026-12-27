package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"relay/kubai"
)

// The icons of Relay, in the color of the text. The pointer over a button has
// its icon play its motion (see drawIcon).
var (
	sidebarIcon     = icon(kubai.Sidebar)
	terminalIcon    = icon(kubai.Terminal)
	plusIcon        = icon(kubai.Plus)
	plusCircleIcon  = icon(kubai.CirclePlus)
	folderAddIcon   = icon(kubai.FolderPlus)
	folderIcon      = icon(kubai.Folder)
	closeIcon       = icon(kubai.X)
	chevronDownIcon = icon(kubai.ChevronDown)
	searchIcon      = icon(kubai.Search)
	branchIcon      = icon(kubai.GitBranch)
	pinIcon         = icon(kubai.Pin)
	settingsIcon    = icon(kubai.Sliders)
	splitRightIcon  = icon(kubai.Columns2)
	splitDownIcon   = icon(kubai.Rows)
	zoomIcon        = icon(kubai.Expand)
	unzoomIcon      = icon(kubai.Shrink)
	commandIcon     = icon(kubai.Command)
	renameIcon      = icon(kubai.Pencil)
	bellIcon        = icon(kubai.Bell)
	mutedIcon       = icon(kubai.BellOff)
	clearIcon       = icon(kubai.Eraser)
	copyIcon        = icon(kubai.Copy)
	updateIcon      = icon(kubai.Download)
	keyboardIcon    = icon(kubai.Keyboard)
	windowIcon      = icon(kubai.AppWindow)
	homeIcon        = icon(kubai.Home)
	appearanceIcon  = icon(kubai.SunMoon)
	backIcon        = icon(kubai.ArrowLeft)
	forwardIcon     = icon(kubai.ArrowRight)
	equalizeIcon    = icon(kubai.Equal)
	moveIcon        = icon(kubai.SquareArrowRight)
	openedIcon      = icon(kubai.CornerDownRight)
	restartIcon     = icon(kubai.RotateCw)
	reopenIcon      = icon(kubai.Undo2)
	agentsIcon      = icon(kubai.Bot)
	attentionIcon   = icon(kubai.CircleAlert)
	clockIcon       = icon(kubai.Clock)
	checkIcon       = icon(kubai.Check)
	failedIcon      = icon(kubai.CircleX)
	templateIcon    = icon(kubai.LayoutTemplate)
	promptUpIcon    = icon(kubai.ArrowUpToLine)
	promptDownIcon  = icon(kubai.ArrowDownToLine)
	sessionIcon     = icon(kubai.Layers)
	trashIcon       = icon(kubai.Trash)
)

// iconSize is the size of the icons.
const iconSize = 16

// moving are the icons whose pictures at rest are above.
var moving = map[*ui.SVG]*kubai.Icon{}

func icon(of func() *kubai.Icon) *ui.SVG {
	svg := of().SVG()
	moving[svg] = of()
	return svg
}

// drawIcon makes the icon that icon gives, a logo size wide and high or one of
// the above, and follows it. Those above move when lit becomes true.
func drawIcon(icon func() *ui.SVG, size float32, lit func() bool) {
	ui.DynamicOn(icon, func(svg *ui.SVG) {
		if moves, ok := moving[svg]; ok {
			moves.View(lit).Style(icon16, s.NoShrink(true))
		} else {
			drawLogo(svg, size)
		}
	})
}

// under is whether the pointer is over el.
func under(el ui.Element) func() bool {
	over := ui.NewSignal(false)
	el.OnHover(over.Set)
	return over.Get
}

// stillIcon makes an icon that is no button's.
func stillIcon(icon *ui.SVG) { ui.Icon(icon).Style(icon16, s.NoShrink(true)) }
