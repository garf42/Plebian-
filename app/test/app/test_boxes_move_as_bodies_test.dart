// n.app D7 kill test: a screen that teleports. Changing pages blows the boxes
// of the page left off in the direction of travel and brings the boxes of the
// page arrived at in from the far side, to rest exactly home; a box on both
// pages glides from where it stood; a sent message leaves the composer; with
// reduced motion no box is ever drawn away from its place.
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:plebian/ui/kit.dart';
import 'package:plebian/ui/motion.dart';
import 'package:plebian/ui/shape.dart';
import 'package:plebian/ui/shell.dart';

import '../support/fakes.dart';

/// Where a box is drawn on the stage: its centre.
Offset at(GlassState g) => Offset(g.body.x + g.body.ox, g.body.y + g.body.oy);

/// pumpAndSettle, its step and its timeout, for a stage whose day cycles (its
/// ticker never stops): frames until no body moves and nothing but that
/// ticker asks for one.
Future<void> rest(WidgetTester t, Scene scene) async {
  final end = t.binding.clock.now().add(const Duration(minutes: 10));
  do {
    await t.pump(const Duration(milliseconds: 100));
    if (t.binding.clock.now().isAfter(end)) fail('the bodies never rest');
  } while (World.moving([for (final g in scene.glass) if (g.moves) g.body]) || t.binding.transientCallbackCount > 1);
}

void main() {
  // At the artifact's own look: the day cycles under the motion.
  testWidgets('going up the ranking: the page left blows off leftward, the page arrived at curls in from the right and rests home', (t) async {
    phone(t);
    final scene = Scene();
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const Shell(), scene: scene));
    await rest(t, scene);
    expect(t.binding.transientCallbackCount, 1, reason: 'the day cycles');
    final vw = t.view.physicalSize.width / t.view.devicePixelRatio;
    final chat = [for (final g in scene.glass) if (g.moves && g.layer?.name == 'chat' && g.body.alive && !g.float) g];
    final home = {for (final g in chat) g: at(g)};
    expect(chat, isNotEmpty);
    m.setTab(4);
    await t.pump();
    final settings = [for (final g in scene.glass) if (g.moves && g.layer?.name == 'settings') g];
    expect(settings, isNotEmpty);
    for (final g in settings) {
      expect(g.body.alive, isTrue, reason: 'the page arrived at is on its way');
      expect(at(g).dx - g.body.hw, greaterThanOrEqualTo(vw - 1e-6), reason: '${g.id} starts past the right edge');
    }
    for (final g in chat) {
      expect(g.body.mode, 1, reason: '${g.id} is in the wind');
    }
    for (var i = 0; i < 8; i++) {
      await t.pump(const Duration(milliseconds: 16));
    }
    for (final g in chat.where((g) => g.body.alive)) {
      expect(at(g).dx, lessThan(home[g]!.dx), reason: '${g.id} is blown leftward');
    }
    await rest(t, scene);
    for (final g in settings) {
      expect(g.body.mode, 0);
      expect((g.body.x, g.body.y, g.body.a), (g.body.hx0, g.body.hy0, 0.0), reason: '${g.id} rests exactly home');
      expect(g.transform(g.box!.size), isNull, reason: '${g.id} is drawn where it is laid out');
    }
    expect(chat.where((g) => g.body.alive), isEmpty, reason: 'the page left is gone');
  });

  testWidgets("a box on both pages glides from where it stood; the other pages' boxes blow off", (t) async {
    phone(t);
    final scene = Scene();
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const Shell(), scene: scene, tuned: still));
    await t.pumpAndSettle();
    final was = scene.glass.firstWhere((g) => g.id == 'days:2026-11-15' && g.layer?.name == 'chat');
    final from = at(was);
    m.setTab(1);
    await t.pump();
    final now = scene.glass.firstWhere((g) => g.id == 'days:2026-11-15' && g.layer?.name == 'days');
    expect(was.hidden, isTrue, reason: 'one box, not two');
    expect((at(now) - from).distance, lessThan(1e-6), reason: 'it starts where it stood on chat');
    expect(now.body.mode, 2, reason: 'and glides home');
    await t.pumpAndSettle();
    expect((now.body.x, now.body.y), (now.body.hx0, now.body.hy0));
  });

  testWidgets('a sent message leaves the composer and glides into place', (t) async {
    phone(t);
    final scene = Scene();
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const Shell(), scene: scene, tuned: still));
    await t.pumpAndSettle();
    final comp = scene.glass.firstWhere((g) => g.id == 'chat:comp');
    await t.enterText(find.byType(TextField).first, 'the gravel goes by the culvert');
    await t.pumpAndSettle();
    final from = at(comp);
    t.widget<Act>(find.byWidgetPredicate((w) => w is Act && w.label == 'Send')).onTap();
    await t.pump();
    final sent = scene.glass.firstWhere((g) => g.moves && g.layer?.name == 'chat' && g.body.alive && t.any(find.descendant(of: find.byWidget(g.widget), matching: find.text('the gravel goes by the culvert'))));
    expect((at(sent) - from).distance, lessThan(1e-6), reason: 'it starts at the composer');
    expect(sent.body.mode, 2);
    await t.pumpAndSettle();
    expect((sent.body.x, sent.body.y), (sent.body.hx0, sent.body.hy0), reason: 'and rests in its place');
  });

  testWidgets("a grow bubble's height animates and the boxes below reflow with it, both ways", (t) async {
    phone(t);
    final scene = Scene();
    final m = await model(FakeApi());
    m.setTab(4);
    await t.pumpWidget(host(m, const Shell(), scene: scene, tuned: still));
    await t.pumpAndSettle();
    GlassState box(String id) => scene.glass.firstWhere((g) => g.id == id && g.layer?.name == 'settings');
    final model0 = box('set:h:model'), pair = box('set:h:pair');
    for (final open in [true, false]) {
      final was = at(pair).dy;
      m.toggleSection('model');
      await t.pump();
      expect(model0.body.sz, isTrue, reason: 'its height animates (${open ? 'opening' : 'closing'})');
      expect((model0.body.hh - model0.body.lhh).abs(), greaterThan(.5), reason: 'drawn at its old height first');
      expect(pair.body.mode, 2, reason: 'the box below moves with it');
      expect((at(pair).dy - was).abs(), lessThan(1e-6), reason: 'from where it stood');
      await t.pumpAndSettle();
      expect((model0.body.sz, pair.body.y), (false, pair.body.hy0));
    }
  });

  testWidgets('a decided proposal slides into the door and fades while the rows below rise; then the door counts it', (t) async {
    phone(t);
    final api = FakeApi();
    final m = await model(api);
    m
      ..setTab(4)
      ..toggleSection('proposals');
    final scene = Scene();
    await t.pumpWidget(host(m, const Shell(), scene: scene, tuned: still));
    await t.pumpAndSettle();
    ((api.routes['GET /v1/week']! as Map)['brief'] as List).cast<Map>().firstWhere((b) => b['id'] == 'p1')['state'] = 'approved';
    m.refresh();
    await t.pump();
    await t.pump();
    const text = 'Tailscale has a security patch out.';
    Iterable<double> fade() => t.widgetList<Opacity>(find.ancestor(of: find.text(text), matching: find.byType(Opacity))).map((o) => o.opacity);
    // Its colour sweeps in over T; once the section is at rest it goes.
    final section = scene.glass.firstWhere((g) => g.id == 'set:h:proposals');
    var seen = false;
    while (!seen && t.binding.hasScheduledFrame) {
      await t.pump(const Duration(milliseconds: 16));
      seen = fade().any((o) => o > 0 && o < 1);
    }
    expect(seen, isTrue, reason: 'it fades as it goes');
    expect(section.body.sz, isTrue, reason: 'the section shrinks with it');
    expect(find.text(text), findsOneWidget, reason: 'still on its way');
    await t.pumpAndSettle();
    expect(find.text(text), findsNothing);
    expect(section.body.sz, isFalse);
  });

  testWidgets('with reduced motion no box is ever drawn away from its place', (t) async {
    phone(t);
    t.platformDispatcher.accessibilityFeaturesTestValue = const FakeAccessibilityFeatures(disableAnimations: true);
    addTearDown(t.platformDispatcher.clearAccessibilityFeaturesTestValue);
    final scene = Scene();
    final m = await model(FakeApi());
    await t.pumpWidget(host(m, const Shell(), scene: scene, tuned: still));
    await t.pumpAndSettle();
    void inPlace(String when) {
      for (final g in scene.glass.where((g) => g.moves && g.body.alive && g.box != null)) {
        expect(g.transform(g.box!.size), isNull, reason: '${g.id ?? g.kind.name} moved $when');
        expect(g.body.mode, 0, reason: '${g.id ?? g.kind.name} moving $when');
      }
    }

    for (final step in <(String, void Function())>[
      ('changing pages', () => m.setTab(4)),
      ('opening a section', () => m.toggleSection('model')),
      ('closing it', () => m.toggleSection('model')),
      ('back to chat', () => m.setTab(0)),
    ]) {
      step.$2();
      for (var i = 0; i < 20; i++) {
        await t.pump(const Duration(milliseconds: 16));
        inPlace(step.$1);
      }
    }
  });
}
