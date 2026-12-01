// Opens every grow bubble and selects every selectable item on screen, so the
// circles they reveal are on offer: the kill tests press what the owner can.
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/ui/kit.dart';

/// A control behind an IgnorePointer is not on offer (a circle that has not
/// popped in): it cannot be pressed.
bool offered(Element e) {
  var ok = true;
  e.visitAncestorElements((a) {
    if (a.widget is IgnorePointer && (a.widget as IgnorePointer).ignoring) ok = false;
    return ok;
  });
  return ok;
}

/// Presses every closed, offered control that opens or selects, until none is left.
Future<void> expandAll(WidgetTester t) async {
  final pressed = <String>{};
  for (var round = 0; round < 8; round++) {
    final closed = [
      for (final e in find.byType(Act).evaluate())
        if ((e.widget as Act).expanded == false && offered(e) && !pressed.contains((e.widget as Act).label)) e.widget as Act,
    ];
    if (closed.isEmpty) return;
    for (final a in closed) {
      pressed.add(a.label);
      a.onTap();
      await t.pumpAndSettle();
    }
  }
}
