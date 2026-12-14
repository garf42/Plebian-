// n.app D6 kill test: a box drawn flat, outside the light. On every screen,
// every glass box on view is a tower in the shadow pass (unless it floats or
// sits inside another box), and every box and slab on view carries the light
// through its walls that the scene's towers and lamp give it. A shader that
// cannot load leaves the floor plain and says so in the log.
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/ui/light.dart';
import 'package:plebian/ui/shape.dart';
import 'package:plebian/ui/stage.dart';

import '../support/fakes.dart';
import '../support/screens.dart';

/// Two lights alike, stop for stop, to an 8-bit step.
bool alike(List<Glow> a, List<Glow> b) {
  if (a.length != b.length) return false;
  for (var i = 0; i < a.length; i++) {
    if (a[i].ax != b[i].ax || a[i].near != b[i].near || a[i].stops.length != b[i].stops.length) return false;
    for (var j = 0; j < a[i].stops.length; j++) {
      final (c, p) = a[i].stops[j];
      final (d, q) = b[i].stops[j];
      if ((p - q).abs() > .01) return false;
      for (final (x, y) in [(c.a, d.a), (c.r, d.r), (c.g, d.g), (c.b, d.b)]) {
        if ((x - y).abs() > 1.5 / 255) return false;
      }
    }
  }
  return true;
}

void main() {
  for (final MapEntry(key: name, value: (screen, prep)) in screens.entries) {
    testWidgets('$name: every box on view casts its shadow and is lit', (t) async {
      phone(t);
      final scene = Scene();
      final m = await model(FakeApi());
      prep?.call(m);
      await t.pumpWidget(host(m, screen(), scene: scene, tuned: still));
      await t.pumpAndSettle();
      await onView[name]?.call(t);
      final st = t.state<StageState>(find.byType(Stage));
      final light = st.light;
      final view = Offset.zero & t.view.physicalSize / t.view.devicePixelRatio;
      bool inView(Rect? r, State s) => r != null && r.overlaps(view) && t.any(find.byWidget(s.widget));
      final glass = [for (final g in scene.glass) if (inView(g.rect, g)) g];
      expect(glass, isNotEmpty, reason: 'the screen draws boxes');
      final towers = st.shadowTowers();
      int towerAt(Rect r) => towers.indexWhere((w) => (w.x - r.center.dx).abs() < .5 && (w.y - r.center.dy).abs() < .5);
      for (final g in glass.where((g) => !g.nested && !g.float)) {
        final i = towerAt(g.rect!);
        expect(i >= 0 && towers[i].kind == g.kind, isTrue, reason: '${g.id ?? g.kind.name} at ${g.rect} casts no shadow');
      }
      for (final g in glass.where((g) => g.float)) {
        expect(towerAt(g.rect!), -1, reason: 'a float is lit but casts no tower');
      }
      final els = [for (final w in towers) (r: [w.x - w.hw, w.y - w.hh, w.x + w.hw, w.y + w.hh], a: absorption(w.kind, light.h))];
      for (final g in glass) {
        var top = g;
        while (top.host != null) {
          top = top.host!;
        }
        final self = top.float ? -1 : towerAt(top.rect!);
        final r = g.rect!;
        final want = glow(light, [r.left, r.top, r.right, r.bottom], enc01(g.color), absorption(g.kind, light.h), self, els);
        expect(alike(g.lit.value, want), isTrue, reason: '${g.id ?? g.kind.name} (${g.nested ? 'nested' : g.float ? 'float' : 'tower'}) at $r is not lit through its walls');
      }
      expect(glass.where((g) => g.lit.value.isNotEmpty), isNotEmpty, reason: 'the lamp lights the page');
      final slabs = [for (final s in scene.slabs) if (inView(s.rect, s as State)) s];
      expect(slabs, isNotEmpty, reason: 'the nav pill at least');
      for (final s in slabs) {
        final r = s.rect!;
        expect(alike(s.lit.value, slabGlow(light, [r.left, r.top, r.right, r.bottom], els)), isTrue, reason: 'a slab at $r is not lit through its walls');
        expect(s.lit.value, isNotEmpty, reason: 'a slab at $r is not lit');
      }
    });
  }

  testWidgets('a shadow shader that cannot load is reported, not swallowed; the floor stays plain', (t) async {
    final reported = <FlutterErrorDetails>[];
    final was = FlutterError.onError;
    FlutterError.onError = reported.add;
    await t.runAsync(() => Stage.load('shaders/missing.frag'));
    FlutterError.onError = was;
    expect(reported, hasLength(1));
    expect(Stage.program, isNull);
  });
}
