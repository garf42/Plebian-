// Tasks: what waits on the owner (questions and drafts, yellow) and the
// orders kept (green). Discussing one opens chat with it quoted; only the
// owner's own words close one.
import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../strings.dart';
import 'common.dart';
import 'glyph.dart';
import 'kit.dart';
import 'parts.dart';

class TasksPane extends StatelessWidget {
  const TasksPane({super.key});
  @override
  Widget build(BuildContext context) => Loaded('/v1/open', builder: (c, o) {
        Widget item(Json it, {required String tag, required String kind, required Kind tone}) {
          final text = it['text'] as String? ?? '';
          final at = stamp(it['at']);
          void discuss() => quoteAndGo(c, kind, it['id'] as String, text, who: tag, when: at, tone: tone);
          return StatusItem(
            key: ValueKey('tasks:${it['kind']}:${it['id']}'),
            id: 'tasks:${it['kind']}:${it['id']}',
            kind: tone,
            open: true,
            tag: tag,
            time: at,
            text: text,
            onTap: discuss,
            actions: [Disc(Glyph.reply, label: '${S.discuss}: ${text.split('\n').first}', onTap: discuss)],
          );
        }

        return Pane(children: [
          for (final q in (o['questions'] as List? ?? const []).cast<Json>()) item(q, tag: S.question, kind: 'question', tone: Kind.yellow),
          for (final d in (o['drafts'] as List? ?? const []).cast<Json>()) item(d, tag: S.draft, kind: 'draft', tone: Kind.yellow),
          // Kept orders are quoted as lines: the quote kinds have no order kind (G041).
          for (final k in (o['orders'] as List? ?? const []).cast<Json>()) item(k, tag: S.kept, kind: 'line', tone: Kind.green),
        ]);
      });
}
