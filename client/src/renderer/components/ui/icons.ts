// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

export type Shape =
  | ["path", { d: string; transform?: string }]
  | ["rect", { x: number; y: number; width: number; height: number; rx: number }]
  | ["circle", { cx: number; cy: number; r: number }];

// Design system icon set (Icon/bundle.js: 24 grid, 1.75 stroke, round caps).
export const icons = {
  mic: [
    ["rect", { x: 9, y: 3, width: 6, height: 11, rx: 3 }],
    ["path", { d: "M5.5 11a6.5 6.5 0 0 0 13 0" }],
    ["path", { d: "M12 17.5V21" }],
    ["path", { d: "M8.5 21h7" }],
  ],
  "mic-off": [
    ["rect", { x: 9, y: 3, width: 6, height: 11, rx: 3 }],
    ["path", { d: "M5.5 11a6.5 6.5 0 0 0 13 0" }],
    ["path", { d: "M12 17.5V21" }],
    ["path", { d: "M8.5 21h7" }],
    ["path", { d: "M3.5 3.5l17 17" }],
  ],
  headphones: [
    ["path", { d: "M4 15v-2.5a8 8 0 0 1 16 0V15" }],
    ["rect", { x: 3.5, y: 14, width: 4, height: 7, rx: 1.5 }],
    ["rect", { x: 16.5, y: 14, width: 4, height: 7, rx: 1.5 }],
  ],
  "headphones-off": [
    ["path", { d: "M4 15v-2.5a8 8 0 0 1 16 0V15" }],
    ["rect", { x: 3.5, y: 14, width: 4, height: 7, rx: 1.5 }],
    ["rect", { x: 16.5, y: 14, width: 4, height: 7, rx: 1.5 }],
    ["path", { d: "M3.5 3.5l17 17" }],
  ],
  "screen-share": [
    ["rect", { x: 2.5, y: 4, width: 19, height: 13, rx: 2 }],
    ["path", { d: "M8 21h8" }],
    ["path", { d: "M12 17v4" }],
    ["path", { d: "M12 13.5V8" }],
    ["path", { d: "M9.5 10.5L12 8l2.5 2.5" }],
  ],
  hash: [
    ["path", { d: "M5 9h15" }],
    ["path", { d: "M4 15h15" }],
    ["path", { d: "M10 3.5L8 20.5" }],
    ["path", { d: "M16 3.5l-2 17" }],
  ],
  speaker: [
    ["path", { d: "M4 9.5h3.5L12 5.5v13l-4.5-4H4z" }],
    ["path", { d: "M15.5 9a4 4 0 0 1 0 6" }],
    ["path", { d: "M18 6.5a7.5 7.5 0 0 1 0 11" }],
  ],
  lock: [
    ["rect", { x: 5, y: 11, width: 14, height: 10, rx: 2 }],
    ["path", { d: "M8 11V8a4 4 0 0 1 8 0v3" }],
  ],
  "phone-off": [
    [
      "path",
      {
        d: "M3 13.5c5-4.7 13-4.7 18 0l-2 2.6a1 1 0 0 1-1.3.2l-2.4-1.5a1 1 0 0 1-.5-.9V12a11 11 0 0 0-5.6 0v1.9a1 1 0 0 1-.5.9l-2.4 1.5a1 1 0 0 1-1.3-.2z",
      },
    ],
  ],
  // phone-off's handset, lifted
  phone: [
    [
      "path",
      {
        d: "M3 13.5c5-4.7 13-4.7 18 0l-2 2.6a1 1 0 0 1-1.3.2l-2.4-1.5a1 1 0 0 1-.5-.9V12a11 11 0 0 0-5.6 0v1.9a1 1 0 0 1-.5.9l-2.4 1.5a1 1 0 0 1-1.3-.2z",
        transform: "rotate(-135 12 12) translate(0 -1.5)",
      },
    ],
  ],
  send: [
    ["path", { d: "M4 12L20 4l-6 16-2.5-6.5z" }],
    ["path", { d: "M11.5 13.5L20 4" }],
  ],
  plus: [
    ["path", { d: "M12 5v14" }],
    ["path", { d: "M5 12h14" }],
  ],
  sliders: [
    ["path", { d: "M4 7h10" }],
    ["path", { d: "M18 7h2" }],
    ["path", { d: "M4 17h4" }],
    ["path", { d: "M12 17h8" }],
    ["circle", { cx: 16, cy: 7, r: 2 }],
    ["circle", { cx: 10, cy: 17, r: 2 }],
  ],
  sun: [
    ["circle", { cx: 12, cy: 12, r: 4 }],
    ["path", { d: "M12 2.5v2" }],
    ["path", { d: "M12 19.5v2" }],
    ["path", { d: "M4.6 4.6L6 6" }],
    ["path", { d: "M18 18l1.4 1.4" }],
    ["path", { d: "M2.5 12h2" }],
    ["path", { d: "M19.5 12h2" }],
    ["path", { d: "M4.6 19.4L6 18" }],
    ["path", { d: "M18 6l1.4-1.4" }],
  ],
  moon: [["path", { d: "M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z" }]],
  zap: [["path", { d: "M13.5 2.5L5 13.5h6.5l-1 8 8.5-11H12.5z" }]],
  monitor: [
    ["rect", { x: 2.5, y: 4, width: 19, height: 13, rx: 2 }],
    ["path", { d: "M8 21h8" }],
    ["path", { d: "M12 17v4" }],
  ],
  trash: [
    ["path", { d: "M4 7h16" }],
    ["path", { d: "M9.5 7V4.5h5V7" }],
    ["path", { d: "M6 7l1 12.6a1.5 1.5 0 0 0 1.5 1.4h7a1.5 1.5 0 0 0 1.5-1.4L18 7" }],
    ["path", { d: "M10 11v6" }],
    ["path", { d: "M14 11v6" }],
  ],
  // Phone top bar; not in the design system yet (#10).
  menu: [
    ["path", { d: "M4 6.5h16" }],
    ["path", { d: "M4 12h16" }],
    ["path", { d: "M4 17.5h16" }],
  ],
  users: [
    ["circle", { cx: 9, cy: 8, r: 3.5 }],
    ["path", { d: "M2.5 20a6.5 6.5 0 0 1 13 0" }],
    ["path", { d: "M15.5 4.8a3.5 3.5 0 0 1 0 6.4" }],
    ["path", { d: "M18 14.2a6.5 6.5 0 0 1 3.5 5.8" }],
  ],
  // Message actions; not in the design system yet (#10).
  reply: [
    ["path", { d: "M9.5 6.5L4 12l5.5 5.5" }],
    ["path", { d: "M4 12h10a6 6 0 0 1 6 6v1.5" }],
  ],
  forward: [
    ["path", { d: "M14.5 6.5L20 12l-5.5 5.5" }],
    ["path", { d: "M20 12H10a6 6 0 0 0-6 6v1.5" }],
  ],
  copy: [
    ["rect", { x: 8.5, y: 8.5, width: 12, height: 12, rx: 2 }],
    ["path", { d: "M15.5 8.5V5.5a2 2 0 0 0-2-2h-8a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h3" }],
  ],
  "text-cursor": [
    ["path", { d: "M17 21h-1a4 4 0 0 1-4-4V7a4 4 0 0 1 4-4h1" }],
    ["path", { d: "M7 21h1a4 4 0 0 0 4-4" }],
    ["path", { d: "M7 3h1a4 4 0 0 1 4 4" }],
  ],
  pencil: [
    ["path", { d: "M4 20h4.5L19 9.5a3 3 0 0 0-4.5-4.5L4 15.5z" }],
    ["path", { d: "M13 6.5l4.5 4.5" }],
  ],
  // Screen viewing (not in the design system's bundle yet, #10).
  "speaker-off": [
    ["path", { d: "M4 9.5h3.5L12 5.5v13l-4.5-4H4z" }],
    ["path", { d: "M16 9.5l5 5" }],
    ["path", { d: "M21 9.5l-5 5" }],
  ],
  eye: [
    ["path", { d: "M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z" }],
    ["circle", { cx: 12, cy: 12, r: 3 }],
  ],
  "eye-off": [
    ["path", { d: "M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z" }],
    ["circle", { cx: 12, cy: 12, r: 3 }],
    ["path", { d: "M3.5 3.5l17 17" }],
  ],
  expand: [
    ["path", { d: "M14 4h6v6" }],
    ["path", { d: "M20 4l-7 7" }],
    ["path", { d: "M10 20H4v-6" }],
    ["path", { d: "M4 20l7-7" }],
  ],
  shrink: [
    ["path", { d: "M20 10h-6V4" }],
    ["path", { d: "M14 10l6.5-6.5" }],
    ["path", { d: "M4 14h6v6" }],
    ["path", { d: "M10 14l-6.5 6.5" }],
  ],
  fullscreen: [
    ["path", { d: "M4 9V4h5" }],
    ["path", { d: "M20 9V4h-5" }],
    ["path", { d: "M4 15v5h5" }],
    ["path", { d: "M20 15v5h-5" }],
  ],
  "fullscreen-exit": [
    ["path", { d: "M9 4v5H4" }],
    ["path", { d: "M15 4v5h5" }],
    ["path", { d: "M9 20v-5H4" }],
    ["path", { d: "M15 20v-5h5" }],
  ],
  "smile-plus": [
    ["path", { d: "M20.5 12A8.5 8.5 0 1 1 12 3.5" }],
    ["path", { d: "M8.5 14.5a4.5 4.5 0 0 0 7 0" }],
    ["path", { d: "M9 9.5v.5" }],
    ["path", { d: "M15 9.5v.5" }],
    ["path", { d: "M19 2.5v6" }],
    ["path", { d: "M16 5.5h6" }],
  ],
  "log-out": [
    ["path", { d: "M14 4H6.5A1.5 1.5 0 0 0 5 5.5v13A1.5 1.5 0 0 0 6.5 20H14" }],
    ["path", { d: "M10 12h10" }],
    ["path", { d: "M16.5 8.5L20 12l-3.5 3.5" }],
  ],
  // Attachments and voice channel chat; not in the design system yet.
  download: [
    ["path", { d: "M12 4v11" }],
    ["path", { d: "M7.5 10.5L12 15l4.5-4.5" }],
    ["path", { d: "M5 19.5h14" }],
  ],
  file: [
    ["path", { d: "M14 3H7.5A1.5 1.5 0 0 0 6 4.5v15A1.5 1.5 0 0 0 7.5 21h9a1.5 1.5 0 0 0 1.5-1.5V7z" }],
    ["path", { d: "M14 3v4h4" }],
    ["path", { d: "M9 12.5h6" }],
    ["path", { d: "M9 16.5h6" }],
  ],
  play: [["path", { d: "M8 5.5v13l10.5-6.5z" }]],
  server: [
    ["rect", { x: 3.5, y: 4, width: 17, height: 7, rx: 2 }],
    ["rect", { x: 3.5, y: 13, width: 17, height: 7, rx: 2 }],
    ["path", { d: "M7 7.25v.5" }],
    ["path", { d: "M7 16.25v.5" }],
  ],
  image: [
    ["rect", { x: 3.5, y: 4.5, width: 17, height: 15, rx: 2 }],
    ["circle", { cx: 9, cy: 10, r: 1.75 }],
    ["path", { d: "M20.5 15.5 16 11l-9.5 8.5" }],
  ],
  shield: [
    ["path", { d: "M12 3.5 19 6v5.5c0 4.2-2.9 7.7-7 9-4.1-1.3-7-4.8-7-9V6z" }],
    ["path", { d: "m9 12 2.2 2.2L15 10.5" }],
  ],
  list: [
    ["path", { d: "M9.5 6.5h10" }],
    ["path", { d: "M9.5 12h10" }],
    ["path", { d: "M9.5 17.5h10" }],
    ["path", { d: "M5 6.25v.5" }],
    ["path", { d: "M5 11.75v.5" }],
    ["path", { d: "M5 17.25v.5" }],
  ],
  x: [
    ["path", { d: "M6 6l12 12" }],
    ["path", { d: "M18 6L6 18" }],
  ],
  megaphone: [
    ["path", { d: "M4 10v4a1 1 0 0 0 1 1h2l7 4V5L7 9H5a1 1 0 0 0-1 1z" }],
    ["path", { d: "M17.5 9.5a3.5 3.5 0 0 1 0 5" }],
  ],
  "panel-left": [
    ["rect", { x: 3.5, y: 4.5, width: 17, height: 15, rx: 2 }],
    ["path", { d: "M9.5 4.5v15" }],
  ],
  "chevron-left": [["path", { d: "M14.5 5.5 8 12l6.5 6.5" }]],
  "chevron-right": [["path", { d: "M9.5 5.5 16 12l-6.5 6.5" }]],
  "chevron-down": [["path", { d: "M5.5 9 12 15.5 18.5 9" }]],
  "chevron-up": [["path", { d: "M5.5 15 12 8.5l6.5 6.5" }]],
  notes: [
    ["path", { d: "M6.5 3.5h8L18.5 7.5v13h-12z" }],
    ["path", { d: "M14.5 3.5v4h4" }],
    ["path", { d: "M9.5 12h6" }],
    ["path", { d: "M9.5 15.5h6" }],
    ["path", { d: "M9.5 8.5h2.5" }],
  ],
  chat: [["path", { d: "M5 5h14a1.5 1.5 0 0 1 1.5 1.5v9A1.5 1.5 0 0 1 19 17h-8.5L6 20.5V17H5a1.5 1.5 0 0 1-1.5-1.5v-9A1.5 1.5 0 0 1 5 5z" }]],
  more: [
    ["circle", { cx: 6, cy: 12, r: 1 }],
    ["circle", { cx: 12, cy: 12, r: 1 }],
    ["circle", { cx: 18, cy: 12, r: 1 }],
  ],
  smile: [
    ["circle", { cx: 12, cy: 12, r: 8.5 }],
    ["path", { d: "M8.5 14.5a4.5 4.5 0 0 0 7 0" }],
    ["path", { d: "M9 9.5v.5" }],
    ["path", { d: "M15 9.5v.5" }],
  ],
  message: [["path", { d: "M20 14.5a2 2 0 0 1-2 2H9l-4.5 3.5V6a2 2 0 0 1 2-2H18a2 2 0 0 1 2 2z" }]],
  // The minutes' formatting toolbar (FormatToolbar).
  heading: [
    ["path", { d: "M6.5 5v14" }],
    ["path", { d: "M17.5 5v14" }],
    ["path", { d: "M6.5 12h11" }],
  ],
  bold: [
    ["path", { d: "M7 4.5h5.75a3.75 3.75 0 0 1 0 7.5H7z" }],
    ["path", { d: "M7 12h6.75a3.75 3.75 0 0 1 0 7.5H7z" }],
  ],
  italic: [
    ["path", { d: "M10.5 4.5h8" }],
    ["path", { d: "M5.5 19.5h8" }],
    ["path", { d: "M14.5 4.5l-5 15" }],
  ],
  code: [
    ["path", { d: "M8.5 7L3.5 12l5 5" }],
    ["path", { d: "M15.5 7l5 5-5 5" }],
  ],
  link: [
    ["path", { d: "M10 13.5a4.5 4.5 0 0 0 6.8.5l2.9-2.9a4.5 4.5 0 0 0-6.4-6.4l-1.6 1.6" }],
    ["path", { d: "M14 10.5a4.5 4.5 0 0 0-6.8-.5l-2.9 2.9a4.5 4.5 0 0 0 6.4 6.4l1.6-1.6" }],
  ],
  "list-ordered": [
    ["path", { d: "M10.5 6.5h9" }],
    ["path", { d: "M10.5 12h9" }],
    ["path", { d: "M10.5 17.5h9" }],
    ["path", { d: "M4.5 5.25l1.25-.75v4" }],
    ["path", { d: "M4.5 16.25a1.25 1.25 0 0 1 2.5 0c0 1.25-2.5 1.75-2.5 3.25h2.5" }],
  ],
  "list-checks": [
    ["path", { d: "M11.5 6.5h8" }],
    ["path", { d: "M11.5 12h8" }],
    ["path", { d: "M11.5 17.5h8" }],
    ["path", { d: "M4 6.5l1.75 1.75L9 5" }],
    ["path", { d: "M4 17.5l1.75 1.75L9 16" }],
  ],
  quote: [
    ["path", { d: "M4.5 6.5h15" }],
    ["path", { d: "M9.5 12h10" }],
    ["path", { d: "M9.5 17.5h10" }],
    ["path", { d: "M4.5 11.5v6.5" }],
  ],
  check: [["path", { d: "M5 12.5l4.5 4.5L19 7.5" }]],
  user: [
    ["circle", { cx: 12, cy: 8, r: 3.75 }],
    ["path", { d: "M4.5 20a7.5 7.5 0 0 1 15 0" }],
  ],
  "qr-code": [
    ["rect", { x: 3, y: 3, width: 7, height: 7, rx: 1.5 }],
    ["rect", { x: 14, y: 3, width: 7, height: 7, rx: 1.5 }],
    ["rect", { x: 3, y: 14, width: 7, height: 7, rx: 1.5 }],
    ["path", { d: "M14 14h3v3M21 14v.01M17 21h4v-4M14 20.99V21" }],
  ],
  video: [
    ["rect", { x: 2.5, y: 6, width: 13, height: 12, rx: 2 }],
    ["path", { d: "M15.5 10.5l6-3.5v10l-6-3.5z" }],
  ],
  "video-off": [
    ["rect", { x: 2.5, y: 6, width: 13, height: 12, rx: 2 }],
    ["path", { d: "M15.5 10.5l6-3.5v10l-6-3.5z" }],
    ["path", { d: "M3.5 3.5l17 17" }],
  ],
  "camera-flip": [
    ["path", { d: "M4 11a8 8 0 0 1 14.5-3.5" }],
    ["path", { d: "M19 3.5v4.5h-4.5" }],
    ["path", { d: "M20 13a8 8 0 0 1-14.5 3.5" }],
    ["path", { d: "M5 20.5V16h4.5" }],
    ["circle", { cx: 12, cy: 12, r: 2.5 }],
  ],
  camera: [
    ["path", { d: "M4.5 7.5h3L9 5h6l1.5 2.5h3A1.5 1.5 0 0 1 21 9v9a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18V9a1.5 1.5 0 0 1 1.5-1.5z" }],
    ["circle", { cx: 12, cy: 13.25, r: 3.5 }],
  ],
} satisfies Record<string, Shape[]>;

export type IconName = keyof typeof icons;
