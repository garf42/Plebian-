# Design

- `conventions.md` — the owner's contract for the app's look, navigation and motion. It names the files of the handoff it came in; here they are:
  - `fonts/PlebianDialWide-Regular.ttf`, `fonts/OFL.md`, `fonts/FONTLOG.md` — the face, its licence, its log (the app's copy is `app/assets/fonts/plebian_dial_wide/`).
  - `reference/App.dc.html`, `reference/app-logic.js` — the prototype and its engine, holding every value.
    - the app's port of the engine: `app/lib/ui/light.dart` (sun, light, absorption, the light through walls), `app/lib/ui/motion.dart` (the bodies' physics), `app/lib/ui/stage.dart` (the scene after every frame, the shadow pass), `app/lib/ui/shape.dart` (cushion, glass box); the shadow shader is `shaderFS` as `app/shaders/glass.frag`.
    - `app/test/app/reference/vectors.js` runs the engine's own functions for the parity vectors the app's tests read.
  - `icons/*.svg` and `icons/manicule.svg` — every icon and the nav hand (the app draws them from their path data: `app/lib/ui/glyph.dart`, `app/lib/ui/manicule.dart`).
- `wordmark.png`, `wordmark-on-forest.png` — the repository's wordmark (README); the app sets its wordmark in the face.
