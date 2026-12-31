package userscripts

import "embed"

// PrivacyBlurExample is the bundled example userscript for WhatsApp Web.
//
//go:embed privacy-blur-toggle.user.js
var PrivacyBlurExample string

// PrivacyBlurAutoExample is the bundled always-on privacy blur userscript.
//
//go:embed privacy-blur.user.js
var PrivacyBlurAutoExample string

// UndoSendExample is the bundled delayed-send userscript.
//
//go:embed undo-send.user.js
var UndoSendExample string

// FocusModeExample is the bundled chat list focus-mode userscript.
//
//go:embed focus-mode.user.js
var FocusModeExample string

// HideMutedStatusExample is the bundled muted-status hider userscript.
//
//go:embed hide-muted-status.user.js
var HideMutedStatusExample string

// CompactChatListExample is the bundled compact chat list userscript.
//
//go:embed compact-chat-list.user.js
var CompactChatListExample string

// WebRTCShieldExample is the bundled WebRTC local-IP shield userscript.
//
//go:embed webrtc-shield.user.js
var WebRTCShieldExample string

// AudioStickersExample is the bundled WA-audio-stickers userscript wrapper.
//
//go:embed wa-audio-stickers.user.js
var AudioStickersExample string

// AudioStickersAssets holds the unmodified WA-audio-stickers extension scripts.
//
//go:embed wa-audio-stickers/*.js
var AudioStickersAssets embed.FS
