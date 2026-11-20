package project

import "github.com/kipitix/growscada/internal/server/interface/ui/draglist"

// The layout of the Project mode's screens that changes with the screen lives
// here, not in inline styles, because a media query cannot override an inline
// style; the colours and the spacing that do not change with the screen stay
// inline. Each block is scoped by a data attribute of the markup it lays out, so
// it reaches nothing else, and each is drawn with the markup it belongs to.

// panelCSS is the panel of the project (task 98, task 101): its actions follow
// one another in one flow, the last group after a divider and never pushed to
// the far edge, and they wrap by the width alone — the Library's header the
// same way — so every icon stays reachable on a phone. A phone lays both groups
// out as one flow, since a group of its own would claim a row the buttons do not
// need.
const panelCSS = `
[data-deploy-bar] {
	display: flex;
	position: relative;
	align-items: center;
	flex-wrap: wrap;
	gap: 10px;
	padding: 6px 10px;
	border-bottom: 1px solid var(--border);
	background: var(--bg-elevated);
}
[data-deploy-bar] [data-panel-left],
[data-deploy-bar] [data-panel-right] {
	display: flex;
	align-items: center;
	gap: 10px;
	min-width: 0;
}
[data-deploy-bar] [data-panel-left] {
	flex-wrap: wrap;
}
[data-scene-tabs] {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 4px;
}
@media (max-width: 720px) {
	[data-deploy-bar] {
		/* The 44 px buttons need the width: 4 px of padding on a phone leaves
		   the two rows of icons room to hold every action of the panel. */
		padding: 6px 4px;
	}
	[data-deploy-bar],
	[data-deploy-bar] [data-panel-left],
	[data-deploy-bar] [data-panel-right] {
		gap: 4px;
	}
	/* The groups are one flow on a phone: as blocks of their own they would take
	   rows for themselves, though the buttons fit the rows the width gives
	   (task 101). */
	[data-deploy-bar] [data-panel-left],
	[data-deploy-bar] [data-panel-right],
	[data-deploy-bar] [data-scene-tabs] {
		display: contents;
	}
}
`

// scenesPageCSS is the place of the Scene editor on the screen (task 101): the
// Scenes list beside the page of the Scene on a desktop screen, one at a time
// on a phone. The list's width is the person's — a custom property set on the
// element, so a media query can take it back and let the list fill the phone —
// and the divider that drags it is gone with the second column.
const scenesPageCSS = `
[data-scenes-list] {
	display: flex;
	flex-direction: column;
	width: var(--scene-list-width, 220px);
	flex-shrink: 0;
	box-sizing: border-box;
}
[data-scene-workspace] {
	display: flex;
	flex-direction: column;
	flex: 1;
	min-width: 0;
	min-height: 0;
}
/* The handle a Scene row is dragged by, as the Library's list of types has it
   (task 101): the browser's own drag on a desktop screen, a pointer on a
   phone. */
[data-scene] [data-scene-grip],
[data-scene] [data-scene-grip-space] {
	width: 20px;
	height: 24px;
	flex-shrink: 0;
}
[data-scene] [data-scene-grip] {
	display: inline-flex;
	align-items: center;
	justify-content: center;
	cursor: grab;
	color: var(--text-muted);
}
[data-scene] [data-scene-grip]:active {
	cursor: grabbing;
}
@media (max-width: 720px) {
	[data-scenes-page] {
		flex-direction: column;
	}
	[data-scenes-list] {
		width: auto;
		flex: 1 1 auto;
	}
	[data-scenes-page] [data-scene-divider] {
		display: none;
	}
	[data-scenes-page][data-screen="list"] [data-scene-workspace] {
		display: none;
	}
	[data-scenes-page][data-screen="scene"] [data-scenes-list] {
		display: none;
	}
		[data-scenes-page] [data-scene-row] {
		min-height: 48px;
	}
	[data-scene] [data-scene-grip],
	[data-scene] [data-scene-grip-space] {
		width: 24px;
		height: 32px;
	}
	[data-scene-tabs] button {
		min-width: 44px;
		min-height: 44px;
	}
}
`

// sceneDragCSS is the style of a Scene row being dragged: the row lifted, the
// row a drop would land on and the hint of the row under the pointer (task 101).
// ui/draglist draws it once, scoped by the prefix of the list.
var sceneDragCSS = draglist.CSS(sceneDragPrefix)

// tagsPageCSS is the layout of the Tags page (task 98): two panes on a desktop
// screen and two screens on a phone, as the selection page has them (ui/picker).
const tagsPageCSS = `
[data-tags-page] {
	display: flex;
	flex-direction: row;
	flex: 1;
	min-width: 0;
	min-height: 0;
	gap: 16px;
	padding: 8px 16px;
	box-sizing: border-box;
	font-size: 13px;
}
[data-tags-page] [data-tags-list] {
	display: flex;
	flex-direction: column;
	flex: 0 0 220px;
	min-width: 0;
	min-height: 0;
	padding-right: 12px;
	box-sizing: border-box;
	border-right: 1px solid var(--border);
}
[data-tags-page] [data-tags-rows] {
	flex: 1;
	min-height: 0;
	overflow-y: auto;
	margin-top: 4px;
}
[data-tags-page] [data-tags-details] {
	display: flex;
	flex-direction: column;
	flex: 1 1 auto;
	min-width: 0;
	min-height: 0;
	overflow-y: auto;
	box-sizing: border-box;
}
[data-tags-page] [data-tags-back] {
	display: none;
}
@media (max-width: 720px) {
	[data-tags-page] {
		gap: 0;
		padding: 4px 8px;
	}
	[data-tags-page] [data-tags-list] {
		flex: 1 1 auto;
		border-right: none;
		padding-right: 0;
	}
	[data-tags-page] [data-tags-details] {
		overflow-y: auto;
	}
	[data-tags-page][data-screen="list"] [data-tags-details] {
		display: none;
	}
	[data-tags-page][data-screen="details"] [data-tags-list] {
		display: none;
	}
	[data-tags-page] [data-tags-back] {
		display: flex;
		align-items: center;
		margin-bottom: 4px;
	}
	[data-tags-page] [data-tag-row] {
		min-height: 48px;
	}
	[data-tags-page] button {
		min-width: 44px;
		min-height: 44px;
	}
}
`

// importsPageCSS is what the Imports page (task 98) and its window need on a
// phone: the window, fixed at 620 px for a desktop screen, fits the screen it is
// opened on and its controls are reachable with a finger (44 px).
const importsPageCSS = `
[data-import-dialog] {
	max-width: calc(100vw - 32px);
	box-sizing: border-box;
}
@media (max-width: 720px) {
	[data-imports-page] button {
		min-height: 44px;
	}
	[data-import-dialog] button,
	[data-import-dialog] select {
		min-height: 44px;
	}
	[data-import-dialog] [data-import-library-row] {
		min-height: 44px;
	}
}
`
