// The root: the five top-level pages behind the nav pill, and chat with its
// composer floating over it.
import 'package:material_ui/material_ui.dart';

import '../model.dart';
import '../strings.dart';
import 'admin.dart';
import 'common.dart';
import 'glyph.dart';
import 'journal.dart';
import 'kit.dart';
import 'parts.dart';
import 'shape.dart';
import 'stage.dart';
import 'tasks.dart';

class Shell extends StatefulWidget {
  const Shell({super.key});
  @override
  State<Shell> createState() => _ShellState();
}

class _ShellState extends State<Shell> {
  double _composer = G.row;

  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    final pad = MediaQuery.paddingOf(context);
    // Each page is a layer of the stage; Journal holds two (days and taps).
    final panes = [
      SceneLayer('chat', shown: m.tab == AppModel.chatPage, child: ChatPane(bottom: _composer + 2 * G.margin)),
      JournalPane(shown: m.tab == AppModel.journalPage),
      SceneLayer('tasks', shown: m.tab == AppModel.tasksPage, child: const TasksPane()),
      SceneLayer('omi', shown: m.tab == AppModel.omiPage, child: const OmiPane()),
      SceneLayer('settings', shown: m.tab == AppModel.settingsPage, child: const SettingsPane()),
    ];
    return Scaffold(
      backgroundColor: Colors.transparent,
      body: Stack(children: [
        for (final (i, pane) in panes.indexed) Positioned.fill(child: Shown(on: m.tab == i, child: pane)),
        // The composer floats over chat; it stays built so it keeps its size and quote.
        Positioned(
          left: G.margin,
          right: G.margin,
          top: G.top + pad.top,
          bottom: G.margin + pad.bottom,
          child: Shown(
            on: m.tab == AppModel.chatPage,
            child: SceneLayer(
              'chat',
              shown: m.tab == AppModel.chatPage,
              float: true,
              child: Align(
                alignment: Alignment.bottomCenter,
                child: _Measured(onHeight: (h) => h != _composer ? setState(() => _composer = h) : null, child: const Composer()),
              ),
            ),
          ),
        ),
        const Chrome(),
      ]),
    );
  }
}

/// Reports its child's height after every layout.
class _Measured extends StatelessWidget {
  const _Measured({required this.onHeight, required this.child});
  final ValueChanged<double> onHeight;
  final Widget child;
  @override
  Widget build(BuildContext context) => LayoutBuilder(builder: (context, _) {
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (!context.mounted) return;
          final h = context.size?.height;
          if (h != null) onHeight(h);
        });
        return child;
      });
}

/// Chat: one thread with Plebian, newest at the bottom, under today's row (the
/// day's page, which holds its claims).
class ChatPane extends StatefulWidget {
  const ChatPane({super.key, required this.bottom});
  final double bottom;
  @override
  State<ChatPane> createState() => _ChatPaneState();
}

class _ChatPaneState extends State<ChatPane> {
  final _keys = <String, GlobalKey>{};

  GlobalKey _key(String id) => _keys.putIfAbsent(id, GlobalKey.new);

  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    final focus = m.focus;
    if (focus != null) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        final e = m.thread.where((e) => e['id'] == focus).firstOrNull;
        final c = e == null ? null : _keys[AppModel.mergeKey(e) ?? focus]?.currentContext;
        // Centred, so the message is clear of the composer floating below.
        if (c != null) Scrollable.ensureVisible(c, alignment: .5, duration: M.t(context), curve: Curves.ease);
        m.focus = null;
      });
    }
    // shortcut: the whole loaded thread is built (no lazy list) so a
    // notification can scroll to any message; page it when threads grow long.
    return Pane(reverse: true, bottom: widget.bottom, children: [
      Loaded('/v1/today', builder: (c, p) => DayRow(date: p['date'] as String? ?? '', taps: (p['taps'] as List? ?? const []).length, line: pageLine(p))),
      for (final e in m.thread)
        KeyedSubtree(
          key: _key(AppModel.mergeKey(e) ?? e['id'] as String),
          child: EventItem(e, onBrowser: () => push(context, const BrowserPage())),
        ),
      // A message the server has not echoed yet keeps the identity its echo will have.
      for (final (id, text, quote, status) in m.pending) Message(id: 'chat:m:$id', mine: true, text: text, quote: quoteOn(quote), stamp: status ?? ''),
    ]);
  }
}

/// The composer: a vivid float a control row high, growing to hold a quote in
/// its source's colour. Its circle sends.
class Composer extends StatelessWidget {
  const Composer({super.key});
  @override
  Widget build(BuildContext context) {
    final m = AppModel.of(context);
    final q = m.quote;
    final scene = SceneScope.of(context);
    void send() {
      final id = m.send();
      // The message leaves the composer.
      if (id != null) scene?.launch('chat:m:$id', from: 'chat:comp');
    }

    return Glass(
      kind: Kind.vivid,
      open: true,
      id: 'chat:comp',
      padding: const EdgeInsets.all(G.rim),
      child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, spacing: G.rim, children: [
          if (q != null)
            QuoteBox(
              who: q.who,
              when: q.when,
              text: q.text,
              kind: toneOf(q.tone),
              clamp: 2,
              open: true,
              trailing: Disc(Glyph.x, label: S.removeQuote, onTap: m.clearQuote),
            ),
          Padding(
            padding: const EdgeInsets.only(left: G.inner),
            child: Row(spacing: G.rim, children: [
              Expanded(
                child: Semantics(
                  label: S.message,
                  textField: true,
                  child: TextField(
                    controller: m.composer,
                    focusNode: m.composerFocus,
                    minLines: 1,
                    maxLines: null,
                    textCapitalization: TextCapitalization.sentences,
                    style: T.text(),
                    cursorColor: K.ink,
                    decoration: InputDecoration.collapsed(hintText: S.messagePh, hintStyle: T.text(color: K.half)),
                  ),
                ),
              ),
              Disc(Glyph.send, label: S.send, onTap: send),
            ]),
          ),
        ]),
    );
  }
}
