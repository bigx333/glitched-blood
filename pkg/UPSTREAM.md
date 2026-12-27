# Vendored Blood packages

Copied unchanged from https://github.com/anomalyco/blood at `v0.0.22` (`0d07ddcf89721ce27cff19f8a346029fc0f28937`), MIT (see `LICENSE`).
They live at the path upstream uses so their manifests need no edits. Every local change must be listed here.

## Local changes

New files are ours alone; "hook" marks an edit to an upstream file to carry over on a rebase.

### pty: the program in front

- New in `pty/pty.blood` and `pty/pty.c`: `Pty.foreground` and `blood_pty_foreground`, the name of the program that has the terminal, for the question before a shell ends. `Pty.front_group` and `Pty.group_lives` end that program with the shell, also when it ignores the hangup, and only while it is in the shell's session. Tests: `app/ptyhost/ptyhost_tests.blood`.

### http: taking a WebSocket client apart

- Hook, `http/client/ws_client.blood`: `WsConn.into_parts` and the private `socket_into_duplex`, at the end of the file. `app/rpc` needs the transport, the protocol state and the events already decoded to watch the socket together with a `std.sys.Waker` in one poller.

### http: IPv6 for the clients that block

They refused IPv6 addresses; the reactor already dialed them, after the IPv4 ones. Now they race the two families as Go does (RFC 6555).

- New: `http/h1/dial_race.blood` (`fetch_families`, `fetch_dial_both`), `http/ipv6_tests.blood`.
- Hooks: `http/h1/fetch.blood` (`fetch_ip_addr`, `fetch_dial_one`, `fetch_remaining_dialable`, the start of `fetch_dial`, which now needs `std.sys.Poll`) and `http/h1/stream_client.blood` (`stream_dial_addrs`). `FetchError.UnsupportedAddress` stays, unused. Tests: `http/fetch_tests.blood`. Docs: `http/README.md`.

### http: proxies

Without them, servers behind a company's proxy can't be reached. The rules are those of Go's `http.ProxyFromEnvironment`; nothing changes for a program that doesn't provide `http.ProxiedBy`.

- New: `http/h1/proxy.blood` (`Proxy`, `ProxyRules`, the layer `ProxiedBy`, the `CONNECT` exchange, `fetch_proxy`, `fetch_route`, `proxy_head`), `http/proxy_tests.blood`, whose tables are the answers of Go's `httpproxy`.
- Hook, `http/h1/fetch.blood`: the operation `HostLookup.proxy` (its default answers none) and `FetchError.Proxy`, which `http/client/live.blood` and `http/app/testkit.blood` match. Layers that wrap a lookup forward it with `..`: `http/host_lookup_cached.blood`, `PreResolvedLookup` in `http/h1/egress_reactor.blood`.
- Hook, the clients: each asks `fetch_proxy`, passes the answer to what writes the request and dials, and takes addresses from `fetch_route` instead of `fetch_addresses`. `http/h1/fetch.blood` (`socket_dial` opens the tunnel), `http/h1/pool.blood`, `http/h1/stream_client.blood` (`stream_open_tunnel`), `http/h2/socket.blood`, `http/client/ws_client.blood`.
- Hook, the reactor: `PreparedOpen.proxy`, `ClientSlot.proxy` and the phase `Tunneling` between `Connecting` and `TlsHandshake` (`step_tunnel`; `begin_tls` is the second half of `begin_connected`) in `http/h1/outbound_reactor.blood`; `reactor_prepare_attempt` and `batch_dns_host` in `http/h1/egress_reactor.blood`.
- Missing: proxies reached over TLS or SOCKS5, which Go can use.

### ui: right and middle mouse buttons (macOS)

- New: `ui/context.blood` (`View.on_context`, `View.on_middle_click`), `ui/context_tests.blood`, `ui/mac/pointer_mac.inc`, `ui/mac/nova_smoke_mac.m`, `ui/nova_mac_tests.blood`.
- Hook, `ui/mac/shell_mac.m`: `MacShell.alt_owner` and `ctrl_click`; `#include "pointer_mac.inc"` before `blood_ui_poll_impl`; the first branch of its mouse dispatch calls `shell_route_alt_button`; a left `EV_UP` carries modifiers.
- Docs: the button notes in `ui/README.md` and `ui/AGENTS.md`.

### ui: letter spacing, line height and tabular digits on `ui.Font`

Backported from upstream `origin/dev` (`7d6d509`), same fields, defaults and wire bits, without dev's presentation scale, soft breaks and right-to-left changes. On a rebase to a release that has them, drop every hook here except the macOS drawing, which upstream lacks.

- New: `ui/mac/text_style_mac.inc`, `ui/font_style_tests.blood`.
- Hooks from upstream: `ui/slab/slab.blood` (`Font`), `ui/slab/{field,rev}.blood`, `ui/gpu/{encode,paint_text,abi}.blood` (`run_style` in clip lane 1), `ui/host/text.blood`, `ui/text/measure_cache.blood`, `ui/inspect/tape.blood`, `ui/field/layout.blood`, `ui/view.blood` (`measure_bytes`), and their tests. `size_of<ui.Style>()` grows by 8.
- Hook, ours, `ui/mac/metal_mac.m`: the font, width, label and frame caches key on slot plus feature bits; text attributes come from `copy_text_attrs`; `shape_runs_to_glyphs` places lines at the run's pitch.

### ui: app-supplied fragment shaders (macOS)

- New: `ui/shader.blood`, `ui/shader_tests.blood`, `ui/mac/shader_mac.inc`, `ui/mac/shader_prelude.metal.inc`, `ui/mac/shader_entry.metal.inc`, `ui/nova_stubs.c` (the calls on Linux and Windows), `ui/examples/nova/`.
- A shader draw is an `ImageInst` whose `image` has bit 30 set; its payload rides in the frame's text bytes and `uv` says where. No host ABI struct or `WindowHost` call changed.
- Hook, `ui/mac/metal_mac.m`: `UiMetal.shaders`; the include before `draw_images` and a branch in its loop; `shader_encode_passes` in `encode_frame_passes`; `shader_capture` after the images are partitioned; the reset in `ui_metal_destroy`.
- Hook, Blood: `ImageAt` gains `data_at`, `data_len` and `time`; `Decl.drifting` counts live shaders; `Shown.paint_ns` is set by `paint_live`; `emit_images_before` calls `shader_inst`; `append_extras` shifts `data_at`; the idle check in `step.blood` asks `drifting()` even without canvases; `package.blood` lists `nova_stubs.c`.
- `ShaderDraw.made`: that many quads which the shader places itself, for many small ones that follow from a few numbers. A shader with `#define SHADER_MAKES` has `ShaderMade make(uint i, float time, constant Uniforms &u)`, which the vertex stage calls for each quad: its rectangle, and `a` and `b` for the fragments (`ShaderIn.a`, `.b`). Nothing but the uniforms goes through the frame then. Without the define the source is as before.

### ui: CSS shadows, sRGB blending and font smoothing (macOS)

- New: `ui/gpu/shadow.blood` (`Shadow`, `Shadows`), `ui/render_options.blood`, `ui/paint_options_tests.blood`, `ui/mac/paint_mac.inc`.
- A shadow is a `QuadInst` of kind 32, or 33 when inset, with its geometry in `border` and its color in `second_ink`.
- Hook, `ui/mac/shaders.metal.inc`: the shadow kinds behind `UI_NOVA_PAINT`; every fragment's output through `ui_out`, which is the identity unless `UI_SRGB_BLEND` is set. With both unset the source compiles to what upstream's does, so `shaders.metallib` is upstream's and only the source hash in `shaders_metallib.inc` was restamped (SHA-256 of `ui_types.metal.inc` followed by `shaders.metal.inc`). A window that needs either compiles the source at run time, once; Metal caches the result.
- Shaders that lay one color over another themselves (border over fill, gradient and glass rims) take each through `ui_out` first and return `quad_mixed`, so they mix in the target's space too.
- With font smoothing on, baselines rest on the pixel at or below them (`snap_baseline`), as in AppKit; upstream rounds to nearest.
- With font smoothing on, a glyph starts at one of `ceil(100 / (3 * em))` places in a pixel, five at most, `em` in pixels: Core Graphics' own rule for AppKit's text. `glyph_phase` packs the place and their number; upstream's four are the plain numbers 0 to 3, so its atlas keys are unchanged.
- `blood_ui_set_face_smoothing` leaves a font slot out: its runs take the shade `UI_SHADE_FLAT` and upstream's places.
- `Font.tabular_digits` asks for `tnum` by its OpenType tag (`copy_key_features`), beside a face's own features, as many app fonts ignore Core Text's number spacing. `FACE_TABULAR_MONO` keeps upstream's way.
- Text a shader fills is placed glyph by glyph by the same rules, and smoothed for `ShaderText.color`. Tests: `ui/glyph_tests.blood`.
- Hook, `ui/mac/metal_mac.m`: `UiMetal.encoded`, `font_smoothing` and `glyph_shade`; `target_format` wherever a render target or its pipeline is made; `quad_pipeline`; the glyph cache key has the shade in bits 51 and 52; live shader reload is refused while blending in sRGB.
- Hook, `ui/mac/{shell_mac.m,ui_abi.h}`: `blood_ui_set_render_options`.
- Hook, Blood: `Style.shadows`; `quad_reach`, `surface_reach` and `emit_surface` in `ui/gpu/encode.blood`; `shadow_quad` in `ui/gpu/abi.blood`; the matching test in `ui/inspect/layout_lint.blood`.

### ui: wrapping rows

- New: `ui/slab/wrap.blood` (`View.wrap`), `ui/wrap_tests.blood`.
- Hook: `Kind.Wrap` in `ui/slab/slab.blood`; one arm in each pass of `ui/slab/layout.blood`; the kind lists in `ui/a11y.blood` and `ui/slab/memo_layout.blood`.

### ui: names, placeholders, eased turns and the ellipsis

- New: `ui/ease.blood` (`Bezier`), `ui/naming_tests.blood`.
- Hook: `View.name` and `View.placeholder` in `ui/view.blood`, over `Mark.name` and `Mark.hint`; read in `ui/a11y.blood`, `ui/gpu/encode.blood` (`field_hint`) and `ui/slab/memo.blood`.
- Hook: `Drift.Turn` in `ui/canvas.blood`.
- Hook, `ui/mac/metal_mac.m`: text ends in an ellipsis past `UI_TRUNCATE_SLACK` (0.05 pt), not a whole point.

### ui: scale of a box and its children

Backported from upstream `origin/dev` (`7d6d509`): `Style.scale`, `anchor_x`, `anchor_y` and `Prop.Scale`, without dev's rotation, overscroll and separate `scales_y`. On a rebase to a release that has them, drop every hook here except the two properties of ours.

- Hooks from upstream: `Rect.scaled_xy`; `Shown.scales`; the transform in `ui/routing/projection.blood`; `scaled` and `tri_scaled` in `ui/canvas.blood`; `ui/window/{surface,reserve}.blood`; `ui/slab/motion.blood` and `ui/motion/style.blood`; the scale in clip lane 2 of a text run (`ui/gpu/{encode,paint_text,paint_rect}.blood`, `ui/ui_clips.h`), which `ui/mac/metal_mac.m` applies to glyphs shaped at their natural size.
- New, ours: `ui/motion/press.blood` (`Style.press_scale`, over `Tracks.pressed`), `ui/scale_tests.blood`. Hooks: `Tracks.press_to` before `commit` in `ui/step.blood`; `Tracks.held_scale` in `commit` and `style_change`; `Style.enter_scale` beside `enter_dy` in `ui/slab/motion.blood`. `Shadows.scaled` in `ui/gpu/shadow.blood`.
- `size_of<ui.Style>()` grows by 24.

### ui: web pages in a window (macOS)

- New package `ui/webview/` (`ui.webview`), `ui/examples/nova/pages.blood`, `ui/mac/ui_surface.h`, `ui/mac/surface_mac.inc`, `ui/mac/surface_order_mac.inc`, `ui/gpu/surface_images.blood`. `WebView.pass_edges` leaves strips along a page's sides to the interface around it. `WebView.mark_corner` draws marks over a page's corner, and `keep_cursor` in `ui/mac/shell_mac.m` holds the window's own pointer where a page lies over it and leaves the place to it.
- On macOS 14 WebKit shows an empty page, without an error, for an address with a port it refuses, as 6000. `webview_mac.m` tells of it as a failure (`WV_PORT_REFUSED`), as later systems report by themselves.
- A frame carries its `View.surface` placements as its last images, marked by bit 29 of `image`. `blood_ui_present_frame` cuts them off before anything counts or draws images and hands them to the package that registered with `UiSurfaceHost`. No host ABI struct, `WindowHost` call or run loop changed.
- Hook, `ui/mac/shell_mac.m`: the includes; `surface_split` and `shell_place_views` in `blood_ui_present_frame` (which does nothing without pages now and in the last frame, as each transaction goes to the window server); the wheel branch asks `surface_passes_wheel`.
- A key a page has no use for comes back: WebKit sends it up the responder chain to the view that holds the page, and that gives it to `keyLeft:in:` (`ui/mac/page_keys_mac.inc`), which sends it on with `UI_MOD_LEFT` (`ui_host_abi.h`). `InputMeta.left` in `ui/step.blood` lets it run a shortcut of the window and nothing else; tested in `ui/left_key_tests.blood` and by `nova_smoke --pages`.
- Only one of a page and the engine's controls has the keyboard and shows it (`ui/mac/page_keys_mac.inc`). A page that gets the keyboard sends the `UI_A11Y_ACT_FOCUS` action without a control, which takes the engine's focus away. Whatever gets the engine's focus takes the keyboard from the page, but not while something lies over all of the page. Typing into that needs the window's own view (`keys_need_focus`), so the page then only lends the keyboard and gets it back when nothing has the focus any more (`lent_keys`). The host learns of it from the upper half of `blood_ui_present_frame`'s flags (`Shown.focus_mark`, `UI_PRESENT_FOCUS_SHIFT`). Tested in `ui/page_press_tests.blood` and by `nova_smoke --pages`.
- Beside an open menu a page has the pointer, and a press there both goes to the page and closes the menu, as MyGo's `webViews.press` does. `View.lets_by` (`ui/pass_by.blood`) marks the menu's box over the window. The marked rect has `radii[0] > 0` in `blood_ui_set_overlay_hits`, isn't among what covers a page (`emit_covers`), and hears of the press as an `EV_DOWN` with `UI_MOD_LEFT`, which presses nothing else. Tested in `ui/pass_by_tests.blood`, `ui/page_over_tests.blood` and by `nova_smoke --pages`.
- New: `ui/hover_by.blood` (`View.hovers_by`), `ui/hover_by_tests.blood`. A menu's box over the window hears of presses, but doesn't take the hover: as in MyGo (`hitLayers`), what is under the pointer beside the menu keeps its hover look, and that goes along with the pointer. `Scene.pick_hover` and `hover_in` look past such a node; presses, moves and scrolling still go through `Scene.pick`.
- New: `ui/carried.blood` (`View.carried`), `ui/carried_tests.blood`. A control that is dragged away doesn't look pressed any more, as MyGo ends the press when a drag begins: it lights up only while the pointer is on it. The drag goes on. `View.picture` is for the copy that follows the pointer: the pointer goes through it and what is in it.
- A page inside an overlay lies under the overlay layer as every page does, and shows through a hole: `emit_page_hole` puts a quad of kind 36 where it is, in paint order, which the renderer draws as the shader's vibrancy hole when the overlays have a layer of their own (`open_page_holes` in `ui/mac/paint_mac.inc`). `emit_covers` lists what lies over it, called after `encode` in `ui/window/shell.blood`: the page's `hitTest:` leaves those places alone, and `uiSurfaceBlocked` its keys. Hooks: `surface_takes_point` in `UiOverlayMetalView`'s `hitTest:`, `surface_is_blocked` in `shell_overlay_blocks_view`. Tested in `ui/page_over_tests.blood`, and with a real page by `nova_smoke --pages`.
- Hook, Blood: `SurfacePlacement.opacity` and `scale` in `ui/window/surface.blood`; `emit_surfaces` at the end of `encode_gpu`, and room for it in `reserve`.

### ui: window chrome, menus, status item, links, dropped files, single instance (macOS)

- New: `ui/app_host.blood` (`AppHost`), `ui/app_host_tests.blood`, `ui/mac/app_mac.inc`; `check_app` in `ui/mac/nova_smoke_mac.m`; the calls in `ui/nova_stubs.c`.
- Places that drag the window or take files travel in the frame as surfaces do, with `UI_SURFACE_REGION` in `flags` (`emit_places` in `ui/gpu/surface_images.blood`).
- Hook, `ui/mac/shell_mac.m`: `MacShell.app`; `UiMetalView` asks `app_mouse_down` first, doesn't pass a press on to AppKit's title bar when the app has drag places, and answers `mouseDownCanMoveWindow`; `app_window_opened` at the end of `blood_ui_open`; `shell_place_regions` in `blood_ui_present_frame`; the include after the menus, whose `g_edit_menu` and `g_close_menu_item` an app's menu bar replaces.
- Hook, Blood: `Mark.place` in `ui/view.blood`, read in `ui/a11y.blood` and `ui/slab/memo.blood`; `is_clickable` is no longer private.
- `NativeItem.Item.badge_color` writes the badge into the item's title with that color behind it, as MyGo does (`app_color_badges`). A `WindowFrame` with `full_screen` opens the window at its frame and takes it into full screen once it shows (`app_window_shown`, called in `blood_ui_set_visible`); `nova_smoke --fullscreen` checks that in a virtual machine.
- `ui.set_dock_icon` and `ui.dock_icon` in `ui/app_host.blood`, `ui/dock_icon_tests.blood`; `ui/mac/dock_mac.inc`: the running app's icon in the Dock, by `NSApp.applicationIconImage`, so nothing is written into the bundle. The picture is given in the sizes `tools/macos/icns.py` puts into the bundle's icon; on macOS 14 the same picture then looks the same both ways. macOS 26 and later draws a bundle's icon in a shape of its own, a little smaller and with a shadow. A process without a place in the Dock, and hosts without one, only remember the picture. `check_dock` in `ui/mac/nova_smoke_mac.m`; `nova_smoke --dock SECONDS PNG...`, by hand and only in a virtual machine, shows it with a badge.

### ui: gradients at any angle, edges on whole pixels, a bobbing drift

- New: `ui/gpu/turned.blood` (quad kind 34 and the loose flag, 128). Tests: `ui/paint_options_tests.blood`, `ui/naming_tests.blood`.
- Hook: `Gradient.angle`, `start` and `end` in `ui/gpu/abi.blood`; the kind in `ui/mac/shaders.metal.inc` behind `UI_NOVA_PAINT` (the library's hash is restamped), and in `ui/inspect/layout_lint.blood`; `emit_surface` in `ui/gpu/encode.blood`.
- Hook: `RenderOptions.snap_edges`; `snap_quads`, `snap_images` and the clips in `encode_frame` of `ui/mac/metal_mac.m`, after each is copied; `loose_flag` wherever quads and images get their flags.
- Hook: `Drift.Bob` in `ui/canvas.blood`.

### ui: telling the app the size a node was laid out at

- New: `ui/tip.blood` (`View.tip`, `Scene.tips`), `ui/app/tip.blood` (`Runner.tips`), `ui/tip_tests.blood`.
- `View.feels_pointer` and `Tips.felt`, in the same file: the node under the pointer that changes with it, and where on it the pointer is. `Mark.feels` in `ui/view.blood`, kept in `ui/slab/memo.blood`.
- Hooks: `Mark.tip` in `ui/view.blood`, shifted with a kept memo in `ui/slab/memo.blood`; `Ephemera.tips` in `ui/routing/ephemera.blood`, noted at the start of `InputDriver.begin_input_with_meta` in `ui/step.blood`.
- New: `ui/size.blood` (`View.on_size`, `Scene.settle_sizes`, `SizeDriver`), `ui/size_tests.blood`, `ui/app/size_tests.blood`.
- Hook: `SizeDriver` between the step and the present in `ui/window/run.blood` and `ui/app/runner.blood`, each with a `Sizing` stage; `InputDriver.begin_size` in `ui/step.blood`, an input probe under a key of its own; `Mark.known` in `ui/view.blood` and `ui/slab/memo.blood`.

### ui: secret fields

- New: `ui/field/secret.blood`, `ui/secret_tests.blood`, `ui/mac/secure_mac.inc`; `check_secure` in `ui/mac/nova_smoke_mac.m`, which `ui/nova_mac_tests.blood` builds with `UI_NOVA_TEST` to count the calls without making them. `nova_smoke --secure-real`, by hand, makes them.
- A secret field is declared as bullets, in `declare_field_styled`, and `take_field_change` turns a change against them into one against the text. So nothing after the declaration has the text to leak. The top bit of `FieldBinding.text_rev` tells the two apart.
- Hook, Blood: `FieldSpec.secret`, `FieldBinding.secret` and wiping in `SimpleFieldBook` in `ui/view.blood`; `TextField.secret` and `FieldChange.secret` in `ui/field/`; no copy, no preedit and `ImeCursor.secret_at` in `ui/slab/field.blood`; `SECURE` in `ui/a11y.blood`. `ImeCursor.pad` is 1 for a secret field.
- Hook, `ui/mac/shell_mac.m`: `secure_sync` where a window becomes or stops being key, closes or is adopted, and in `blood_ui_set_ime_cursor`; no text for input methods. `ui/mac/a11y_mac.m`: the secure subrole.

### ui: popovers drawn beside their button

- New: `ui/popover_tests.blood`.
- `Style.unclipped`: a box, its children and their hits ignore the clips around it. Hooks: the field and `Decl.is_unclipped` in `ui/slab/slab.blood`; the branch before `p_clip` is used in `ui/routing/projection.blood`; `push_scroll` for such a node in both walks of `ui/a11y.blood`, and the stop in `a11y_local_area`.
- `Reply.Note(msg)` on a `Down`: the app hears of the press, and it is routed again past what the app then took away. Hooks: the variant and `INPUT_REPLY_NOTE` in `ui/view.blood`; `press_again`, `InputDriver.noted` and the two `Down` arms of `AfterInputProbe` in `ui/step.blood`; `Routing.past_retired`, read by `Scene.pick` and `pick_input_below` in `ui/routing/routes.blood` and cleared in `step_begin`.
- A node marked `View.decorative` is no Tab stop: `has_decorative_mark` in `ui/routing/projection.blood`, asked in `push_region`.

### ui: windows resized from the app's own loop (macOS)

- New: `ui/mac/resize_mac.inc`. AppKit follows a dragged edge in a loop of its own, where a view can be laid out again but not drawn anew. `resize_begin` ends that loop as it starts, with a release posted ahead of the real events, and `resize_event` and `resize_apply` follow the drag from `blood_ui_poll`. Upstream's live relayout still serves resizes that don't start with a press on an edge.
- Hook, `ui/mac/shell_mac.m`: `viewWillStartLiveResize`, the first branch of the mouse dispatch and the end of its loop in `blood_ui_poll_impl`.
- `nova_smoke --resize [ms]`, by hand, shows a window behind the app in use and drags its edges with events of its own.
- `resize_let_go` sets the last size as soon as the release is read, before the next event: a move or a press waiting behind the release used to end the drag a few steps short.
- `resize_keep` ends such a drag by telling AppKit that a resize began (`_windowLayoutWillResize` and `_saveWindowLayoutForScreenLayout`, private and only called where they exist). AppKit forgets sizes a program sets, and went back to the one before the drag after full screen or a change of the displays. `nova_smoke --fullscreen`, by hand and only in a virtual machine, checks it.

### ui: memos inside scopes

- New: `ui/slab/scope_memo.blood`, `ui/scope_memo_tests.blood`. Upstream runs a memo inside `View.scope` uncached, as a view's memo book is typed by its messages. `ScopeMemos` holds a book for each type of message and depth of scopes, in typed boxes.
- Hook: `scope_enter`, `scope_restore_buffers` and `View.begin` in `ui/view.blood`, whose `View.scope` now needs `Child: std.Storable`; `take_memo` and `reset_memo` in `ui/slab/memo.blood`. Two tests in `ui/scope_tests.blood` that stated the old limit.

### ui: wheel to outer handlers, image corners, measuring limits, rich text on the clipboard

- New: `ui/wheel_tests.blood`, `ui/image_corner_tests.blood`.
- A wheel or pan an `on_input` passes on goes to the next `on_input` around it before anything scrolls. Hooks: `ask_wheel` and `ProbeRole.Wheel` in `ui/step.blood`, `Scene.pick_input_around` in `ui/routing/routes.blood`.
- An image is cut by its own style's corners: `emit_images_before` in `ui/gpu/encode.blood`.
- `ui/text/measure_cache.blood` keeps 32,768 widths (2 MiB of text) instead of 1,024 and measures 8,192 a pass instead of 256: a long chat has thousands of words. The memory is only taken as it fills. Two tests in `ui/measure_text_tests.blood` read the limits instead of stating them.
- `ui.desktop.clipboard_write_rich` copies text with its HTML and Markdown as one item (macOS only): `RichText`, a call in `Host` and `MemoryDesktopCtrl`, and `blood_ui_desktop_clipboard_write_rich` in the three native files.

### ui: rotation, and moving a box without laying it out

- New: `ui/gpu/turn.blood`, `ui/mac/turn_mac.inc`, `ui/turn_tests.blood`.
- `Style.rotation` is upstream `origin/dev`'s field and motion track (`Prop.Rotation`), drawn another way: there only Android draws it, one subtree a frame. Here a turned subtree gets draw bands of its own, named by a transparent quad of kind 35 (`QUAD_TURN`), and the shaders turn those bands. Up to 32 a layer. `Style.dx` and `dy` are ours.
- Hook, Blood: the fields in `ui/slab/slab.blood` and `View.style`; `r.x`, `r.y` and `turned` in `ui/routing/projection.blood`; `turn_rows` in `encode_rows` and at the end of `encode_gpu`; `Rotation` beside `Scale` in `ui/slab/motion.blood`, `ui/motion/style.blood`, `ui/window/reserve.blood`, `ui/step.blood` and `ui/slab_motion_tests.blood`. `size_of<ui.Style>()` grows by 8.
- Hook, `ui/mac/shaders.metal.inc`: `TURNED`, `FRAG_PT` and `TURN_ARG`, which are nothing without `UI_NOVA_PAINT` (the library's hash is restamped). `ui/mac/metal_mac.m`: `draw_layer` and `bind_target_px`.

### ui: symbols that fill a share of their box (macOS)

- New: `ui/mac/icon_fill_mac.inc`, `ui/icon_fill_tests.blood`. `IconSpec.fill` travels in `IconRun.size_milli` with the top bit set.
- Hook: `emit_icon` in `ui/gpu/encode.blood`; `lookup_or_raster_icon` and `shape_icons_to_insts` in `ui/mac/metal_mac.m`.

### ui: windows nobody can see, and late drawables (macOS)

- New: `ui/mac/cover_mac.inc`, `ui/mac/drawable_mac.inc`; `check_cover` in `ui/mac/nova_smoke_mac.m`, and by hand `nova_smoke --cover SECONDS`, `--watch SECONDS`, `--ends N` and, built with `-DUI_NOVA_PAGES` and `ui/webview/mac/webview_mac.m`, `--pages N`.
- `nextDrawable` can wait a second. `take_drawable` asks on a queue of its own and gives up after 50 ms, or 4 ms behind other windows; the drawable brings a new frame when it comes. An occluded window ticks ten times a second instead of with the display.
- A frame for the screen that isn't shown is owed (`frame_owed`): dropped in the renderer, failed by the GPU, or let go by the window server. Another is asked for until one is, since the engine believes the last was. `blood_ui_present_frame` compares `ui_metal_dropped_frames` for that. `presentedTime` counts only once the display has reported one, as a virtual machine's gives 0 for every frame.
- In a virtual machine with macOS 14 a window can stay on an earlier frame for good, also one with a bare `CAMetalLayer` and none of this code: its window server logs "Defer Lock missing release" at that moment. Nothing here can free it; a new window is well again. A real Mac (macOS 27.3) doesn't do it: the same bare window was right after each of 340 changes, 120 of them with the drawable taken on the main thread and 120 on a queue as here.
- Hook: both `nextDrawable` calls, `ui_metal_destroy` and the fields in `ui/mac/metal_mac.m`; `set_display_link_active`, `windowDidChangeOcclusionState:` and `detach_appkit` in `ui/mac/shell_mac.m`.

### ui: an open menu and the pointer

- New: `ui/cover.blood`, tested in `ui/bars_tests.blood`: `feeling`, which bars, tips and shapes ask what is over the rest, and `around`: what floats unclipped is not in the list it was opened in.

### ui: what opens lies over what is drawn later

- New: `ui/lift.blood` (`View.lift_floats`, `View.lift`, `View.place_lifted`), `ui/lift_tests.blood`. A lifted subtree moves in the declaration itself, at the end of `draw`, so layout, paint, routes and screen readers need no order of their own. The tables keep the room that the window reserved (`move_rows`), as declaring what comes in later frames may not allocate.
- Hook: `Mark.lifts` in `ui/view.blood` and `ui/slab/memo.blood`; `Decl.lifting` and `lifted` in `ui/slab/slab.blood`; `Decl.declared_in` in `fill_ancestor_trail` (`ui/view.blood`) and `Decl.is_in` in `ui/focus_within.blood`, for which it stays in the box it was declared in.
- Hook: `Decl.turns` and `order` in `ui/slab/slab.blood`, the order of declaration; `tab_stop` in `ui/tab_reveal.blood` and `add_tab` in `ui/routing/routes.blood` follow it, so Tab goes from a button into what it opened.

### ui: scroll bars

- New: `ui/bars.blood` (`View.bar_style`, `View.bars`, `View.scrolled`), `ui/bars_tests.blood`. Nothing changes for a window whose `draw` never calls `View.bar_style`.
- The bars are worked out in `commit` from the frame before and where everything lies, and kept in `Shown.bars`. A bar that shows for having moved keeps its deadline there too, so nothing else has a timer.
- Hook: `Decl.bar_style` and `Shown.bars`, `bar_at`, `bar_under` and `frame` in `ui/slab/slab.blood`; `Mark.bars` and `scrolled` in `ui/view.blood` and `ui/slab/memo.blood`; `ListAt.offset` and `total` in `ui/slab/fenwick.blood`; `Ephemera.bar_drag`; `fill_bars` in `commit`, and `reserve_bars` before both calls of it (`ui/step.blood`, `ui/window/shell.blood`), as `commit` may not allocate; `emit_bars` in `ui/gpu/encode.blood`.
- Hook, `ui/step.blood`: `bar_input` first in `begin_input_with_meta`, `tell_scrolled`, and the deadlines in `moving`, `wants_frame` and `next_deadline_ns`.
- `ui.always_show_bars` in `ui/app_host.blood` and `ui/mac/app_mac.inc`.

### ui: the pointer's shape

- New: `ui/cursor.blood` (`View.cursor`, `Scene.cursor`), `ui/cursor_tests.blood`, `ui/mac/cursor_mac.inc`. Upstream leaves the shape to the app.
- Hook: `Mark.cursor` in `ui/view.blood` and `ui/slab/memo.blood`; `Ephemera.cursor`; `set_cursor` after each turn in `ui/window/run.blood` and `ui/app/runner.blood`. The rest of the shapes CSS names, with what stands in for one the system lacks, in `ui/mac/cursor_mac.inc`, and all of them in `PointerCursor` (`ui/host/abi.blood`, `ui/interaction.blood`) and `ns_cursor_for` in `ui/mac/shell_mac.m`; `ui/pointer_cursor_tests.blood` counts them.

### ui: Back and Forward (macOS)

- New: `ui/back.blood`, `ui/back_tests.blood`, `ui/mac/back_mac.inc`, after MyGo's `internal/darwin/surface.go` and `swipe.go`. A mouse's side buttons and `swipeWithEvent:` arrive as keys; two-finger swipes are followed in the engine, which knows what scrolled sideways.
- Hook: `KeyIn.Back` and `Forward`, `Input.Wheel.swipe`, `PageSwipe.follow` first in `begin_input_with_meta` and `note_wheel_taken` where a handler took a wheel event, all in `ui/step.blood`; the codes in `ui/window/core.blood` and `ui/interaction.blood`; the poll loop of `ui/mac/shell_mac.m`.

### ui: text the app edits itself, for screen readers

- New: `ui/text_input.blood` (`View.text_input`), `ui/text_input_tests.blood`, `ui/mac/a11y_text_mac.inc`.
- New: `ui/mac/ime_text_mac.inc`, `ui/input_text_tests.blood`. With `replaces`, input methods read the field's text too, from what the host has for screen readers, and name a range of it to replace: `UI_EV_SELECT_TEXT` comes as `Input.SelectText` and `InputKind.SelectText` right before the text (`insertText:`, `setMarkedText:`, `selectedRange`, `markedRange` and `attributedSubstringForProposedRange:` in `ui/mac/shell_mac.m`). Upstream tells them only what is being composed. Its own fields stay so.
- `InputEvent.tabbed` and `by_keys` say of `Focus` how it came: set in `try_sync_input_focus` in `ui/step.blood`.
- Hook: `Mark.input` in `ui/view.blood` and `ui/slab/memo.blood`; `Sem.text` and the role in `ui/a11y.blood`, which travels in `A11yNode.reserved` with the selection in `pos_in_set` and `set_size`; the element's role, selection and notification in `ui/mac/a11y_mac.m`.

### ui: the weight of a font file (macOS)

- New: `ui/mac/font_weight_mac.inc`, `ui/font_weight_tests.blood`. `file_desc` in `ui/mac/metal_mac.m` takes the weight and picks the nearest face in the file, for drawing and measuring. Upstream takes the first face, whatever its weight.

### ui: a field's caret when the app gives the focus back

An overlay takes the focus with `cmds.focus`, and the caret with it: a `View.field` then started again at the last change of its text.

- New: `ui/field_return.blood` (`note_left_field`, `place_field_back`), `ui/field_return_tests.blood`.
- Hooks: `left_fields` and `left_next` in `ui/routing/ephemera.blood`; `clear_focus_state` in `ui/routing/authority.blood`; in `ui/step.blood` `Effect.Focus` in `run_effect`, `activate_confirmed_focus` and `resolve_pending_focus`. A focus that Tab or a press brings is as before.

### ui: whether the focus is in a part of the window

- New: `ui/focus_within.blood` (`View.on_focus_within`), `ui/focus_within_tests.blood`. `SizeDriver` in `ui/size.blood` runs its messages after those of `View.on_size`, told apart by `Told.request`.
- Hook: `Mark.focus_within` in `ui/view.blood` and `ui/slab/memo.blood`; the request in `InputDriver.begin_size` in `ui/step.blood`.

### ui: what comes under a resting pointer

- New: `ui/rehover.blood`, `ui/rehover_tests.blood`. A new layout works out again what's under the pointer, also when something scrolls below it, unless the pointer holds something; at most four times a second, for a `draw` that takes away what it finds hovered. Upstream waits for the pointer to move.
- Hook: `repick` in `ui/step.blood`; `Ephemera.repicks`, `repicks_from` in `ui/routing/ephemera.blood`. Two tests in `ui/hover_query_tests.blood` expected the old way.

### ui: a button's name while its text is covered

- `ui/a11y.blood`: when an overlay covers all the text that names a button, that text still names it (`A11yVisibleText.covered`, `note_text`, `resolve_pending_names`). Upstream leaves the button without a name. Tests: `ui/covered_name_tests.blood`.

### ui: the Edit menu (macOS)

- New: `ui/mac/edit_mac.inc`. A click on an item of the Edit menu reaches fields the engine draws as the item's keys, and ⌥⇧⌘V pastes in them. Upstream's menu does nothing there. `app_role_item` in `ui/mac/app_mac.inc` has MyGo's items.
- Hook: `edit_mods` where the poll loop in `ui/mac/shell_mac.m` reads a key's modifiers.

### ui: keys that nobody takes scroll

- New: `ui/scroll_keys.blood`, `ui/scroll_keys_tests.blood`. The arrows scroll by 40 points, Page Up, Page Down, Space and Shift-Space by a page less 40, Home, End and on macOS Command-Up and Command-Down to the ends. The innermost box around the focus that can still move that way does, or the one under the pointer if nothing around the focus scrolls. A `View.scroll` moves by itself; a list with `total`, and a box with `View.scrolled`, hears a precise `Wheel`. A key that is bound, that a handler takes or that a field moves its caret with scrolls nothing, nor does Space where `View.text_input` says that text is typed. As in MyGo's `ui/scrollkeys.go`, but for places a box snaps to. A key that comes before the frame of a message scrolls at once too, from where the app says the contents are by then.
- Hook, `ui/step.blood`: in the `.Key` branch, after `own_key`, `start_key_scroll`.
- `Ephemera.keys_in` is the box that keys scrolled around the focus. Should the focus go with a row that a list no longer draws, keys and Tab go on from there (`left_scroller`), until something else has the focus or the pointer presses.
- No longer private: `Reveals.push` and `part_way` in `ui/tab_reveal.blood`, `backdrop_covers_node` in `ui/routing/authority.blood`.

### ui: Tab goes to what is scrolled out of view

- New: `ui/tab_reveal.blood`, `ui/tab_reveal_tests.blood`. Tab stops at every declared control that a `View.scroll`, a list or a box with `View.scrolled` clips, and those bring it into view. Upstream stops only at what shows, and scrolls nothing. A focus that shows no more goes on from its place, where upstream starts over. That holds before the frame of a message or of the last key, too: `moved_since` says how far what scrolls has moved since the frame that shows.
- Hook: `own_key` and `next_reveal` in `ui/step.blood`, `Ephemera.reveals` in `ui/routing/ephemera.blood`; `scrolled_of`, `is_disabled_node` and `laid_scroll_range` are no longer private.

### ui: radio groups

- New: `ui/radio_group.blood` (`View.radio_group`), `ui/radio_group_tests.blood`. As in MyGo's `RadioGroup`, the controls in the box are one Tab stop, at the chosen one, and the arrows, Home and End press another and give it the focus.
- Hook: `Mark.radio_group` in `ui/view.blood`, kept in `ui/slab/memo.blood`; `is_passed_by_tab` in `ui/routing/projection.blood`; `reach_of` in `ui/tab_reveal.blood`; `group_key` in `ui/step.blood`, for a key that nothing else has used.

### ui: how a surface leaves

- New: `ui/slab/exit.blood` (`Style.exit`: scale, offset and a curve of its own for a node with `fade_exit` and all that's in it), `ui/exit_tests.blood`. Upstream only fades what leaves, in the entrance's time.
- Hook: `Style.exit`, `exit_root`, `exit_up` and `Shown.leaving` in `ui/slab/slab.blood`; `exit_place` and `scale_style` where `ui/routing/projection.blood` works out a row's style; `leave_with`, `keep_leaving`, `move_leaving` in `keep_ghosts` of `ui/slab/motion.blood`; `View.style` in `ui/view.blood`. `size_of<Style>` is 664 now.

### ui: what a node is to a screen reader

- New: `ui/access_role.blood` (`View.role`, `View.splitter`), `ui/mac/a11y_role_mac.inc`, `ui/mac/a11y_table_mac.inc` (tables, their cells' places, headers and order; trees and their rows), `ui/access_role_tests.blood`. The role travels in `A11yNode.reserved`; Linux keeps the role of what the node is made of.
- Hook: `Mark.reads` in `ui/view.blood` and `ui/slab/memo.blood`; `build` and `speak` in `ui/a11y.blood`; `asBits` in `ui/mac/a11y_mac.m`. `View.skip_bare_groups` leaves boxes out that only place things (`Decl.skips_groups`, in `build`), and has a control read as one thing: what takes no input in it is left out and names it (`reads_whole` and `holds_view` in `ui/access_role.blood`, `A11yOwnerFrame.whole`, `told_until` in `build`). Without it the tree is upstream's. Tests: `ui/access_whole_tests.blood`, and `check_tree` in `ui/mac/nova_smoke_mac.m`; `nova_smoke --table SECONDS` shows a table and a tree to other programs. An item of a tree has its level in `Sem.level`, which travels in `A11yNode.pad`; opening and closing it comes as the arrow keys Right and Left. VoiceOver's increment and decrement of a splitter or slider come as arrow keys, by `on_a11y_action` in `ui/mac/shell_mac.m`.

### ui: the ring around what the keyboard has reached

- New: `ui/voice_reveal_tests.blood`; `reveal_node` and `focus_way` in `ui/tab_reveal.blood`. VoiceOver's cursor reaches what is scrolled out of view, as in MyGo: a box with `View.scrolled` keeps such elements in the tree with their real places, as `View.scroll` and lists do, and reads as a scroll area if it moves up and down. Asking for one brings it into view (`Input.Reveal`, `UI_A11Y_ACT_REVEAL`, the Mac's `AXScrollToVisible`), and so does giving it the focus. Upstream cuts them off and scrolls nothing. Rows that a list hasn't declared aren't there, as in MyGo.
- Hook: `a11y_local_area`, `a11y_emitted_ancestor_overflow`, `visibility_signature` and `build` in `ui/a11y.blood`, `Input.Reveal` and `Input.Focus` in `ui/step.blood`, the actions in `ui/window/core.blood` and `ui/mac/a11y_mac.m`, where the pointer also finds nothing of a scroll area beyond its frame.
- New: `ui/focus_ring.blood` (`View.focus_ring`; `View.own_ring` for a control that draws its own), `ui/focus_ring_tests.blood`. As in MyGo, every control that Tab or its own keys brought the focus to has a ring, without asking for one by `Style.focus_for`, and a control with the focus no longer looks pressed; fields still do. Without the call everything is upstream's.
- Hook: `Decl.ring` and `Shown.ring` in `ui/slab/slab.blood`; `Ephemera.by_keys` in `ui/routing/ephemera.blood`, set in `ui/step.blood` where Tab, Enter, Space or a handled key uses a control and taken back by a press; `ring_wanted` and `settle_ring` in `ui/routing/projection.blood`, where `pressed_opacity` still counts for the focus; `ring_corner` and the ring's size in `ui/gpu/encode.blood`.

### ui: smaller additions

- `ui/selection_color.blood` (`View.selection_color`): the colour of selected text in fields, fixed in upstream's `ui/slab/field.blood`. `Decl.selection` in `ui/slab/slab.blood`.
- `PointerCursor.Crosshair` (macOS).
- `InputKind.Mods` has the pointer's place in `x` and `y`: `make_mods_ev` in `ui/step.blood`. Tests: `ui/held_keys_tests.blood`.
- Only the left button moves the focus: `accept_input_down` in `ui/step.blood`. Tests: `ui/right_focus_tests.blood`.
- `View.skip_tab`: Tab passes a node that still takes the pointer, `cmds.focus` and its keys, for a list that is one Tab stop. `Mark.skip_tab` in `ui/view.blood` and `ui/slab/memo.blood`, `is_passed_by_tab` in `ui/routing/projection.blood`, used in `ui/routing/routes.blood`. Tests: `ui/skip_tab_tests.blood`.
- `Style.whole_pixels`: a node and what's in it shown from a whole pixel on, in `ui/routing/projection.blood`. Tests in `ui/scale_tests.blood`.
- `cmds.focus` for a box with `on_click` also waits for an overlay to go, as for a button: `takes_focus` and `focus_shows` in `ui/routing/projection.blood`, used in `ui/step.blood`. Tests: `ui/waiting_focus_tests.blood`.

### ui: no typed letter is lost (macOS)

- New: `ui/mac/room_mac.inc`. The poll loop in `ui/mac/shell_mac.m` leaves events with AppKit while the window's inbox (255) or its committed texts (16) are nearly full. Upstream drops letters then: each key's release pushes one out of a full inbox. Keys that name no window go to the key window. `check_typed` in `ui/mac/nova_smoke_mac.m`.
- Pointer moves carry the keys held (`mods` of `EV_MOVE`), as presses do.
- Letters keep their order with the menu's shortcuts: `app_pick_waits` and `app_pick_turn` in `ui/mac/app_mac.inc`, used in `ui/mac/room_mac.inc` and `blood_ui_poll_impl`. After a pick the loop leaves later events with AppKit until the app has read it and shown what it does.
- New: `ui/app/type_ahead.blood`, `ui/app/type_ahead_tests.blood`. Keys typed while a field that has just opened fades in wait for it to have the focus. Hook: `advance_route` in `ui/app/runner.blood`.
- New: `ui/app/restless.blood`. `Runner.take_restless` says why the loop turned a thousand times in a row, for a quarter of a second or more, without a pause, an event or a frame. That is always a fault, and costs a whole core (as b36169c mended one). Tested in `ui/app/runner_internal_tests.blood`.
- New: `ui/app/after_resize.blood`, `ui/app/after_resize_tests.blood`. A press waits, with what follows it, until the window's new size is laid out. Hooks in `ui/app/runner.blood`: `WindowSlot.laid`, `present_slot`, `advance_route`.
- `windowDidEndSheet:` in `ui/mac/shell_mac.m`: the window is key again once an alert or a file panel on it has gone, unless another of the app's is. With our run loop AppKit leaves that out, and keys went nowhere. `nova_smoke --sheet`, by hand and only in a virtual machine, checks it.
- `keys_need_focus` in `ui/mac/room_mac.inc`: before text goes to an input method, the Metal view takes AppKit's focus from a page that is covered or hidden.
- `menu_perform_key` in `ui/mac/edit_mac.inc`: a chord is offered to the menu bar without its Services, since another program's service took the app's shortcut otherwise (the first press of Shift Command Y).
- `resize_begin` in `ui/mac/resize_mac.inc` also takes over a resize that AppKit starts with the first drag, as macOS 14 does.

### ui: a transition of the whole window

- New: `ui/held.blood`, `ui/held_tests.blood`, `ui/mac/held_mac.inc`, `ui/mac_held_tests.blood`. `Window.hold_picture` draws the last frame once more (`UiLastFrame`, as a screenshot does) into a texture that stays on the GPU, and gives it to shaders as an image, whose ID is external slot 65, one past an app's own. It goes to the queue before the next frame, so nothing waits. A drawable needn't be read, and the layers stay `framebufferOnly`.
- It goes by itself when the window changes its size or scale, or nobody sees it (`ui_metal_resize`, `ui_metal_set_options`, `cover_changed`). A shader that reads it then draws nothing (`shader_draw` in `ui/mac/shader_mac.inc`).
- Hosted pages are views between the window's two layers and not in the picture: `held_open_pages` clears it where they lie, before the overlays are drawn, so that a page shows through as it is. It changes its look when it is told to, not with the transition.
- `View.curtain`: a shader over the whole window, drawn after everything else (`emit_curtain`). It is no node but a field of `Decl`, so the pointer, the focus and screen readers don't notice it. It counts as drifting, but not for `Scene.only_drifts`: it has the display's own rate.
- Hook: `encode_frame_passes`, `image_texture`, `ui_metal_resize`, `ui_metal_destroy` and three fields in `ui/mac/metal_mac.m`; `Decl.curtain` and `Decl.drifting` in `ui/slab/slab.blood`; `encode_gpu` and its room for images in `ui/gpu/encode.blood`; three counters in `ShellCore`; the calls in `ui/shader.blood`, `ui/mac/shell_mac.m` and `ui/nova_stubs.c`, where other hosts say there is none.

### ui: 60 pictures a second for what only spins

- New: `ui/app/pace.blood`, `ui/app/pace_tests.blood`. While nothing moves but strokes with a `Drift` and shaders on the window's clock (`Scene.only_drifts` in `ui/step.blood`), a frame carries `PRESENT_STEADY`. It doesn't for 0.2 s after a wheel, a key, a press or a drag, nor while anything springs, scrolls or fades: then the display's own rate stays.
- New: `ui/mac/pace_mac.inc`, `ui/mac_pace_tests.blood`. The display link is asked for 60 ticks a second then, by `preferredFrameRateRange`, or on a display that isn't a multiple of 60 for the next lower whole number of refreshes. A display of 60 keeps its rate. Upstream asks for 80 to 120 always.
- `Shell.frame_at` in `ui/app/sinks.blood`: a timer for a frame the app draws itself. Where the link is asked for 60, it comes with the tick nearest to its time, so that it adds no frame between two ticks; without ticks for 50 ms it comes by itself. It is timed by the host's clock: `Runner.now_ns` runs ahead to when a tick's frame will show, and the loop then woke each millisecond until the next tick.
- Hook: `present_slot`, `compute_wait_ms`, `fire_due_shell_timers` and `poll_and_begin_route` in `ui/app/runner.blood`; `set_display_link_active` and `blood_ui_present_frame` in `ui/mac/shell_mac.m`. Only macOS gets the flag, as the phones' hosts refuse one they don't know.

### ui: the last frame again, for what only a shader moves (macOS)

Where nothing moves but shaders on the window's clock, the next picture is the last frame with another time. So a tick then draws nothing in the app and lays out, commits and encodes nothing: the renderer has the GPU draw the last frame's buffers once more.

- New: `ui/mac/again_mac.inc` (`ui_metal_again`), which `blood_ui_present_frame` calls for `PRESENT_AGAIN`; the time comes as the text bytes. It returns 0 where a whole frame has to come: before the first one, after a resize or a change to an image it shows, with glyphs, icons or an atlas still owed. The engine then paints one.
- `tick_need` in `ui/step.blood` decides (`Scene.shows_again`, `again_due`), `show_again` in `ui/app/runner.blood` and `Window.show_again` in `ui/window/shell.blood` do it. Strokes with a `Drift` and the curtain need whole frames, as they are computed on the CPU, and so does text that was moving in the last frame.
- `ShaderDraw.slow`, `Decl.only_shaders_drift` and `Pace.beat`: 30 pictures a second where all that moves says it's enough, unless the app's own next frame is due within 50 ms. The loop times them itself (`compute_wait_ms`, `queue_due_timer_ticks`) and the display link rests, as each of its ticks costs several times as much. `ui.shader_clock` is the clock for uniforms.
- `PRESENT_ALONE` and `Pace.settle_alone`: at the display's ticks the host does it by itself (`again_tick` in `ui/mac/shell_mac.m`), without an event for the loop, until the next frame, or until it can't. AppKit asks the system who is in front for each `NSEvent` it hands over (`_NS_SetBasicPasteTelemetry` in a sample of macOS 14), some 6 of 100 samples at 60 ticks a second, and the app's own part of a turn came on top. Not while the app's own next frame is due within 50 ms, as that comes with a tick. A tick must not wait there, as AppKit then hands over neither keys nor messages: it takes the drawable that was asked for after the last picture (`drawable_at_hand` in `ui/mac/drawable_mac.inc`), or leaves the picture out, and gives way to what waits for the loop. Waiting for one, 60 times a second, made a message show after 0.7 s in place of 0.2, or not at all; the part `prompt` of `tools/control/vm/check.py` measures it. A host that doesn't know the flag tells of its ticks as before.
- Hook, `ui/mac/metal_mac.m`: the include after `ui_metal_render_frame`, and before a frame writes to its ring slot a wait until the GPU is done with it, as one shown again reads its slot longer. `UiShaderRec.live` in `ui/mac/shader_mac.inc`.
- Tests: `ui/shader_tests.blood` (the pixels), `ui/app/pace_tests.blood` (how often, and when not).

### ui.app: other packages may depend on it

- Hook: `ffi: Ffi {}` in `ui/app/package.blood`, without which its tests are refused as soon as a package depends on it (a dependent then needs `allow_ffi: true`), and `main` in `ui/app/guide_tests.blood` needs `ui.WindowHost` instead of providing it.

### Files kept for upstream's tests

- `tools/ui-preview/build.sh`, unchanged from `v0.0.22`: `ui/rounded_clip_tests.blood` reads it. The preview itself isn't vendored.

### ui.terminal and vt: Ghostty's ways

`PaneState.like_ghostty` makes a pane behave and look as MyGo's terminal, which is Ghostty's emulator. Without it nothing changes.

- New: `ui/terminal/ghostty.blood` (key encoding, scrolling by points, clearing, searching, pasting at once, quoted paths, line drawing, where the history is for `View.scrolled`), `ui/terminal/ghostty_tests.blood`. A host draws the find bar and the menu itself.
- Left out: `ui/terminal/transport.blood` and its tests, upstream's PTY and WebSocket connections. Nova has its own, and with them every window would have to be granted the network and processes. `ui/terminal/package.blood` needs only `.Fs` now, and neither `http` nor `pty`.
- Hook, `vt/snapshot.blood`: `build_snapshot_above_into`, which `build_snapshot_into` calls with 0; `vt/terminal.blood`: `Terminal.snapshot_above_into`.
- New in `vt`: OSC 52, in `op_dispatch_osc52` of `vt/ops.blood`: a write comes out as iTerm2's `Copy`, a read is answered empty. `osc_limit` (`vt/parser.blood`, used there and in `vt/feed.blood`) lets this one sequence have 8 MiB; the others keep 16 KiB. Tests: `vt/clipboard_tests.blood`.
- New in `vt`: OSC 22, the pointer's shape: `vt/pointer.blood` with its tests, `TermSink.pointer` in `vt/terminal.blood`, and in `vt/ops.blood` the sequence, the mouse modes and the reset. `vt/protocol_wiring_tests.blood` no longer expects 22 and 52 to do nothing.
- Hook, `ui/terminal/session.blood`: `PaneState.ghostty`, `pull`, `link_key`; branches on `ghostty` in `handle_input` (find, paste, keys, text, links), `tick` and `next_tick_deadline_ns` (blink, edge scrolling), `se_handle_resize`, `se_ensure_abs_row_visible`; the snapshot and its comparison count `above_rows`.
- New: `ui/terminal/ghostty_links.blood`, MyGo's rules for links in text, with what the original finds in `ui/terminal/testdata/ghostty_links.jsonl`. `se_detect_link_at_cell` (`ui/terminal/session.blood`) uses it for a pane with `ghostty`, and `HoverLink.others` has the rest of a link that wraps.
- New: `ui/terminal/ghostty_clipboard.blood`, Kitty's clipboard protocol (OSC 5522): copies, and `EPERM` for a read. Hook in `se_handle_osc_ext`; `PaneState.kitty_copy`. `osc_limit` lets this sequence have 8 MiB too.
- New in `vt`: `Terminal.prompt_rows` and `PromptMarks.area`, the rows of the shell's prompt, for `PaneState.click_to_move`; `op_dispatch_osc133` knows the marks P, N and I, and further prompts (`k=`). Tests: `vt/prompt_tests.blood`.
- New in `vt`: `vt/prompt.blood`, `Terminal.clear_prompt`, which `se_apply_resize` calls for a pane with `ghostty`: a shell draws its prompt again at a new size. `Screen.prompt_redraw` keeps what the prompt's mark says of that. `PaneState.wear` changes the theme and tells programs that asked (mode 2031) at once.
- Hook, `ui/terminal/render.blood`: branches on `ghostty` for dim text, matches and their text (`found`), the cursor's size, underline, strikethrough and link color, line drawing, letter spacing and composing text; no scroll bar and no find pill; the grid's top padding moves by `pull`. `rn_emit_letters` draws a long run in pieces, as letter spacing is kept in hundredths of a point; `ghostty_text_h` puts the baseline on its pixel; `Style.whole_pixels` starts the grid on one.
- `vt`'s tests have three failures that upstream's own code has too with this toolchain: "Idle constructors … allocate zero heap bytes", "Kitty pre-exec eviction prune …", "round 5 regression: height-only resize …".
- `KeyIn.Insert`, from the hosts as `UI_KEY_INSERT` (0xF727): `step.blood`, `interaction.blood`, `window/core.blood`, `ui_host_abi.h` and the three shells; on a Mac it is Help. Test in `mac_shell_tests.blood`.
