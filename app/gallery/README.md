# nova.gallery

Renders named scenes headless at 1440x900 @2x to `<nn>-<scene>-<dark|light>.png`, with the names and numbers of `reference/desktop`. Run it from the repository root:

```sh
cd "$(tools/scratch.sh <area> <your paths>)" && blood build nova.gallery.main --dev -o /tmp/nova-port/<area>/gallery
cd <repo> && /tmp/nova-port/<area>/gallery --dump --only chat /tmp/nova-port/<area>/out
```

`--only` keeps scenes whose name contains the text. `--dump` also writes what each picture shows as JSON, which `nova.parity` compares element by element. `NOVA_FONTS` overrides `app/theme/fonts`.

A scene has a window of 1440x900. `small_scene` in `app_scenes.blood` takes the same arguments as `app_scene` and opens the smallest window the app can have, 900x600.

## Add a scene

1. Give your state `impl ui.App<Msg>` and register scenes in a file of your own:

   ```blood
   fn threads_scenes(mut g: Gallery) needs { ui.WindowHost, std.sys.Fs, std.sys.Stdio } {
       g.scene(9, "threads", { dark => threads_state(dark) }) { mut s => }
       g.scene(27, "command-palette", { dark => home_state(dark) }) { mut s => s.key(.Char { ch: 'k' }, .{ cmd: true }) }
   }
   ```

2. Add one line, `threads_scenes(mut g)`, to `scenes` in `main.blood`, and your package to `package.blood`.

The script runs after the first frame settles, and the scene settles again after it unless you set `s.still = true`. Steps: `click`, `click_prefix`, `hover` and `press` by label; `click_at`, `move_to`, `press_at`, `release_at` and `wheel` by point; `key`, `type_text`, `send`, `frame`, `advance(ms)`, `settle`. A label that isn't there fails the run.

The clock starts at `START_NS` and each step takes 16 ms, as in the original's tester, so animations land on the same frame. Build a frozen look for effects: `Look { now_ns: v.now_ns, frozen: true, … }`. Scenes from 90 on have no reference.
