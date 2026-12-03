# Bugs found in other projects while building them with cmd/cc

Found while running Godot (and its thirdparty libraries) built with gd's cc,
whose memory checks fault where native builds happen to work. Each entry
says whether it is undefined behaviour in standard C/C++ (worth reporting)
or only something cc's checks do not allow (not a bug upstream). The local
workaround is in ~/git/godot under `#ifdef __GD_CC__`, with its commit.

## Worth reporting

### Godot: AnimationTimelineEdit casts itself to AnimationTrackEditor

- Where: `editor/animation/animation_track_editor.cpp`, in
  `AnimationTimelineEdit::AnimationTimelineEdit()`:
  `callable_mp((AnimationTrackEditor *)this, &AnimationTrackEditor::_on_filter_updated)`.
- What: `this` is an `AnimationTimelineEdit` (a `Range`); `AnimationTrackEditor`
  is an unrelated class (a `VBoxContainer`). The C-style cast is a
  `reinterpret_cast`, and the callable calls a member function of the wrong
  class on the object. That is undefined behaviour. It works natively only
  because `_on_filter_updated` just calls `emit_signal("filter_changed")`,
  which is `Object`'s, and `Object` is at offset 0 in both. The signal is
  declared on `AnimationTimelineEdit` (its `_bind_methods`).
- Fix: give `AnimationTimelineEdit` its own `_on_filter_updated` that emits
  `filter_changed`, and connect to that.
- Found: opening the editor (EditorNode constructs the animation editor).
- Local: d4c0d2f0f9.

### FreeType: CJK metrics read as Latin metrics (autofit)

- Where: `src/autofit/aflatin.h` `AF_LATIN_CONSTANT`, which casts its argument
  to `AF_LatinMetrics`, used from afcjk.c with `AF_CJKMetrics` and from
  aflatin.c with `hints->metrics`; and `af_latin_hints_compute_segments`
  (aflatin.c), which does `(AF_LatinMetrics)hints->metrics` and is called by
  the CJK hinter (`af_cjk_hints_compute_segments`) with CJK metrics. Also
  `af_latin_hints_link_segments`, through the macro.
- What: the object is an `AF_CJKMetricsRec`; it is read through an
  `AF_LatinMetricsRec` lvalue. Both start with `root` and `units_per_em`,
  but the common-initial-sequence rule only applies to structs that are
  members of the same union, so this violates the aliasing rule
  (C 6.5p7). `AF_LatinMetricsRec` is also larger than `AF_CJKMetricsRec`.
- Fix: read `units_per_em` through a struct of just the common prefix
  (`root`, `units_per_em`), or keep `units_per_em` in `AF_StyleMetricsRec`.
- Found: drawing CJK text or `→` with the editor's fonts (LineEdit
  placeholder in PluginConfigDialog).
- Local: a199c47cfb.

### Godot: a lambda connected to a signal of Input crashes at exit

- Where: `modules/gdscript/gdscript.cpp`, `GDScript::cancel_pending_functions`,
  which locks `GDScriptLanguage::get_singleton()->mutex`.
- What: `Input.joy_connection_changed.connect(func(d, c): ...)` keeps the
  lambda's script alive in `Input`, which is deleted after the GDScript
  language: the script's destructor reads the mutex through a null singleton.
- How to see it: a script with that one line in `_init` and `quit()`, run with
  `godot --headless -s`. Godot 4.7.2 exits with a segmentation fault, after
  everything else worked.
- Fix: return early in `cancel_pending_functions` if there is no singleton, or
  disconnect what scripts connected before the languages finish.
- Found: testing gamepads, 2026-12-01. Nothing is worked around.

## Not bugs upstream (cc's restrictions only)

- GDScript VM (`modules/gdscript/gdscript_vm.cpp`) stores a function
  pointer in its int code array at int alignment through a
  `reinterpret_cast`. It's technically a misaligned/aliasing access, but
  Godot relies on it deliberately and it is fine on the platforms Godot
  supports. Local: f27a8f7327.
- Memory reused as another type (Godot's message queue pages, canvas
  command blocks; ThorVG's `tvgSwRle.cpp` and FreeType's `ftgrays.c` cell
  pools carved into a second array): valid placement-new / malloc reuse,
  only slow under cc (stop-the-world repairs). Local: 8492ff0f3f.
- `fork()` in `OS_Unix` (a Go program can't fork). Local: dfd07210c7.

- glad's EGL declarations (`thirdparty/glad/glad/egl.h`) differ between
  Godot's own files: `EGLNativePixmapType` is X11's `Pixmap`, an integer,
  where `drivers/egl/egl_manager.cpp` includes it and `struct
  wl_egl_pixmap *` where the Wayland display server does, so
  `glad_eglCopyBuffers` and three more are pointers to functions of two
  types. Harmless natively (both are a word). cc's units compare what
  they declare and leave pointers to functions to the call.
