package desktop

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/app-icon.png
var appIconPNG []byte

func svgIcon(inner string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">` + inner + `</svg>`))
}

var (
	icSun       = svgIcon(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2.2M12 19.8V22M4.93 4.93l1.56 1.56M17.51 17.51l1.56 1.56M2 12h2.2M19.8 12H22M4.93 19.07l1.56-1.56M17.51 6.49l1.56-1.56"/>`)
	icMoon      = svgIcon(`<path d="M20.5 14.5A8.5 8.5 0 0 1 9.5 3.5a8.5 8.5 0 1 0 11 11z"/>`)
	icSidebar   = svgIcon(`<rect x="3" y="4" width="18" height="16" rx="3"/><line x1="9" y1="4" x2="9" y2="20"/>`)
	icSettings  = svgIcon(`<circle cx="12" cy="12" r="3.2"/><path d="M9.5 4l.6-2h3.8l.6 2 2.2 1.3 2.1-.5 1.9 3.3-1.5 1.6v4.6l1.5 1.6-1.9 3.3-2.1-.5-2.2 1.3-.6 2h-3.8l-.6-2-2.2-1.3-2.1.5-1.9-3.3 1.5-1.6V9.7L3.3 8.1l1.9-3.3 2.1.5z"/>`)
	icWifi      = svgIcon(`<path d="M5 12.55a11 11 0 0 1 14.08 0"/><path d="M8.53 16.11a6 6 0 0 1 6.95 0"/><circle cx="12" cy="19.5" r="1" fill="currentColor" stroke="none"/>`)
	icUSB       = svgIcon(`<path d="M12 2v14"/><path d="M9 5l3-3 3 3"/><path d="M12 12l5-3v-2"/><path d="M12 14l-5-3V9"/><circle cx="12" cy="19" r="2.5"/>`)
	icOffline   = svgIcon(`<circle cx="12" cy="12" r="8"/><line x1="6.3" y1="6.3" x2="17.7" y2="17.7"/>`)
	icPhone     = svgIcon(`<rect x="6" y="2.5" width="12" height="19" rx="2.5"/><line x1="10.5" y1="18" x2="13.5" y2="18"/>`)
	icRefresh   = svgIcon(`<path d="M21 12a9 9 0 1 1-2.64-6.36"/><polyline points="21 3 21 9 15 9"/>`)
	icCopy      = svgIcon(`<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`)
	icCheck     = svgIcon(`<polyline points="20 6 9 17 4 12"/>`)
	icTarget    = svgIcon(`<circle cx="12" cy="12" r="7"/><line x1="12" y1="2" x2="12" y2="5"/><line x1="12" y1="19" x2="12" y2="22"/><line x1="2" y1="12" x2="5" y2="12"/><line x1="19" y1="12" x2="22" y2="12"/><circle cx="12" cy="12" r="2" fill="currentColor" stroke="none"/>`)
	icReset     = svgIcon(`<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><polyline points="3 3 3 8 8 8"/>`)
	icPlus      = svgIcon(`<line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/>`)
	icMinus     = svgIcon(`<line x1="5" y1="12" x2="19" y2="12"/>`)
	icTrash     = svgIcon(`<polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/>`)
	icTeleport  = svgIcon(`<polygon points="3 11 22 2 13 21 11 13 3 11"/>`)
	icTerminal  = svgIcon(`<polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/>`)
	icChevronUp = svgIcon(`<polyline points="18 15 12 9 6 15"/>`)
	icChevronDn = svgIcon(`<polyline points="6 9 12 15 18 9"/>`)
	icChevUD    = svgIcon(`<path d="M8 9l4-4 4 4"/><path d="M8 15l4 4 4-4"/>`)
	icClose     = svgIcon(`<line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>`)
	icPin       = svgIcon(`<path d="M12 21s-6-5.2-6-10.5a6 6 0 1 1 12 0C18 15.8 12 21 12 21z"/><circle cx="12" cy="10.5" r="2"/>`)
)
