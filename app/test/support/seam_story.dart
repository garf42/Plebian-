// One day on the real server, lived through the app: paired from the server's own link,
// the model connected, the Omi talking in two voices with a double-tap and syncing what
// it heard out of range, owner messages (answering a question and an entry line by
// quoting them), the agent asking, keeping an order, proposing, drafting a local change
// with the heard rows it looked up in view and writing the entry, a tap made in the app
// with its note, a candidate whose pages differ approved into one ready to deploy, and the
// door opened from the phone with a message through it.
// Then every projection the app reads, as the server answers it.
import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:plebian/api.dart';
import 'package:plebian/device/omi_protocol.dart';
import 'package:plebian/main.dart';
import 'package:plebian/model.dart';
import 'package:plebian/services.dart';
import 'package:plebian/ui/journal.dart';
import 'package:plebian/ui/shell.dart';

import 'fake_server.dart' show OmiControl;
import 'fakes.dart';
import 'fixtures.dart' show sha256Hex;
import 'mem_smp.dart';
import 'mem_transport.dart';
import 'real_server.dart';
import 'screens.dart';

/// Where the server still refuses what the app sends as API.md has it, each with the gap
/// that closes it. The drivers check each is still refused, so the day the server
/// answers, its entry goes and the call is checked like every other.
const pending = {
  'POST /v1/setup/texts': 'the texts hand-over: posted {}, the server takes the Google cookies only in the body (G027)',
};

/// Polls [test] until it holds or [within] passes.
Future<bool> until(FutureOr<bool> Function() test, {Duration within = const Duration(seconds: 60)}) async {
  final end = DateTime.now().add(within);
  while (!await test()) {
    if (DateTime.now().isAfter(end)) return false;
    await Future<void>.delayed(const Duration(milliseconds: 200));
  }
  return true;
}

/// The app on the real server: its model, the Api it talks through (recorded), its key,
/// every event the stream delivered, and every projection read (keyed as FakeApi routes
/// are: `GET /v1/days/<date>`).
class Lived {
  Lived(this.server, this.m, this.api, this.signer, this.vault);
  final RealServer server;
  final AppModel m;
  final Recording api;
  final OpensslSigner signer;
  final MemoryVault vault;
  final events = <Json>[];
  final routes = <String, Object?>{};

  Future<Json> get(String path, [Map<String, String>? q]) async => await api.get(path, q) as Json;
}

/// Pairs the app from the server's own link and boots it as main.dart does, with the
/// Omi simulator behind the device seam.
Future<Lived> pairAndBoot(RealServer s) async {
  final parsed = parsePair(s.link);
  expect(parsed, isNotNull, reason: 'the app takes the link `plebian pair` prints: ${s.link}');
  final vault = MemoryVault(), signer = OpensslSigner(), paired = RecordingClient();
  await pair(vault, signer, parsed!.$1, parsed.$2, client: paired);
  late Recording rec;
  final boot = Boot(
    vault: vault,
    signer: signer,
    dir: () async => Directory.systemTemp.createTempSync('plebian'),
    notifier: FakeNotifier(),
    player: FakePlayer(),
    apiFor: (base, token) => rec = Recording(HttpApi(base, token)),
    sim: s.at('omi'),
    service: () async {},
  );
  final m = (await boot.open())!;
  rec.calls.insertAll(0, paired.calls);
  final l = Lived(s, m, rec, signer, vault);
  m.link.events.listen(l.events.add);
  return l;
}

/// The agent's side of the day, as the fixture model answers: each owner message by its
/// words, everything else (landings, tool results) with a plain reply.
Map<String, Object?> _script({String? tap, String? speaker}) => {
      'steps': [
        {
          'match': r'<owner [^>]*>\s*how much battery is on my omi',
          'reply': {
            'tool_calls': [
              {'name': 'use', 'input': {'name': 'omi', 'input': {'question': 'how much battery is on my omi?'}}},
            ],
          },
        },
        {
          'match': r'<owner [^>]*>\s*hold them till monday',
          'reply': {
            'tool_calls': [
              {'name': 'ask', 'input': {'question': 'Who is the second voice in the talk about the culvert?'}},
              {'name': 'keep', 'input': {'words': 'hold them till monday'}},
              {'name': 'propose', 'input': {'lane': 'ideas', 'text': 'Search could suggest the taps near a day you open.'}},
              {'name': 'propose', 'input': {'lane': 'security', 'text': 'Tailscale has a security patch out.'}},
              {'name': 'lookup', 'input': {'source': 'talk'}},
            ],
          },
        },
        {
          // The heard rows the lookup found are in view: a local change is drafted, not run
          // (the draft rule).
          'match': r'(?m)^rows: [1-9]',
          'reply': {
            'tool_calls': [
              {'name': 'run', 'input': {'command': 'echo "culvert pipe: twenty foot, fifty" >> orders.txt'}},
            ],
          },
        },
        {
          'match': r'<owner [^>]*>\s*the second voice is dale',
          'reply': {
            'tool_calls': [
              {
                'name': 'entry',
                'input': {
                  'lines': [
                    {'text': 'Dale quoted the culvert pipe.', 'tap': ?tap, 'heard_by': ?speaker},
                    {'text': 'You held the orders till Monday.'},
                  ],
                },
              },
            ],
          },
        },
        {
          // Asked after the owner's last message, so nothing the owner says later closes it
          // (n.loop D40): the open question GET /v1/open carries.
          'match': r'<owner [^>]*>\s*yes, dale quoted the culvert pipe',
          'reply': {
            'tool_calls': [
              {'name': 'ask', 'input': {'question': 'Does the culvert pipe go to the quarry or to the yard?'}},
            ],
          },
        },
      ],
      'default': {'text': 'Noted.'},
    };

/// The owner types and sends, as the composer does; the owner's pause passes on the
/// server's clock, so the loop takes it.
Future<void> say(Lived l, String text, {Quote? quote}) async {
  final m = l.m;
  m.composer.text = text;
  m.quote = quote;
  final id = m.send()!;
  expect(await until(() => m.thread.any((e) => e['client_msg_id'] == id)), isTrue, reason: "the owner's message comes back on the event stream");
  await l.server.advance(const Duration(minutes: 2));
}

Future<Json> _week(Lived l) => l.get('/v1/week');
List<Json> _brief(Json w) => (w['brief'] as List).cast<Json>();

/// A candidate release whose program renders no page as this one does: every page since
/// the last deploy differs, so its deploy waits on the owner's approval (PL-06).
Future<String> _candidate() async {
  final d = Directory.systemTemp.createTempSync('plebian-candidate');
  final bin = File('${d.path}/plebian/bin/plebian')..createSync(recursive: true);
  bin.writeAsStringSync('#!/bin/sh\n[ "\$1" = version ] && echo "seam 5eacand1da7e" && exit 0\n[ "\$1" = replay ] && exit 0\nexit 1\n');
  await Process.run('chmod', ['755', bin.path]);
  final tgz = '${d.path}/candidate.tar.gz';
  final r = await Process.run('tar', ['-czf', tgz, '-C', d.path, 'plebian']);
  expect(r.exitCode, 0, reason: '${r.stderr}');
  File('$tgz.sha256').writeAsStringSync('${sha256Hex(File(tgz).readAsBytesSync())}  candidate.tar.gz\n');
  return tgz;
}

/// Lives the day; returns the app on the server with every projection read.
Future<Lived> liveTheDay(RealServer s) async {
  final l = await pairAndBoot(s);
  final m = l.m, api = l.api;
  final omi = OmiControl(s.at('omi'));
  await s.control('model', '/control/script', _script());

  // The model, connected and chosen as the Model card does.
  final model = await api.send('POST', '/v1/setup/model', json: {'base_url': '${s.at('model', '/anthropic')}', 'api_key': s.fixture('model')['key']}) as Json;
  final listed = (model['models'] as List).cast<Json>();
  await api.send('POST', '/v1/setup/model/select', json: {'provider_id': model['provider_id'], 'model': listed.first['id'], 'role': 'main'});

  // Backups to a second disk; updates without a token (no repository to reach).
  await api.send('POST', '/v1/setup/backups', json: {'second_disk': Directory.systemTemp.createTempSync('plebian-disk').path, 'offsite': ''});
  await api.send('POST', '/v1/setup/updates', json: {'github_token': '', 'mechanic': ''});
  for (final p in pending.keys) {
    final sp = p.indexOf(' ');
    await expectLater(api.send(p.substring(0, sp), p.substring(sp + 1), json: <String, dynamic>{}), throwsA(isA<ApiError>()),
        reason: '$p is answered now: ${pending[p]} is closed, so take it out of `pending`');
  }

  // The Omi: two voices live, a double-tap while they talk; the stretch lands when the
  // link drops and comes back. Then talk out of range, synced late as a stored file.
  expect(await until(() => m.link.omiConnected), isTrue, reason: 'the app links the Omi simulator');
  final talk = omi.talk([
    {'speaker': 'a', 'text': 'the twenty foot culvert pipe is three forty', 'pause_ms': 400},
    {'speaker': 'b', 'text': 'fifty should do it, down by the gravel', 'pause_ms': 0},
  ]);
  await Future<void>.delayed(const Duration(seconds: 2));
  expect(await omi.doubleTap(), {'heard': true});
  await Future<void>.delayed(Duration(milliseconds: ((await talk) as Json)['duration_ms'] as int));
  await omi.range(false);
  expect(await until(() => !m.link.omiConnected), isTrue);
  await omi.range(true);
  expect(await until(() => m.link.omiConnected), isTrue);
  Future<List<Json>> heard() async => [
        for (final d in ((await l.get('/v1/days'))['days'] as List).cast<Json>())
          ...((await l.get('/v1/days/${d['date']}'))['heard'] as List).cast<Json>(),
      ];
  expect(await until(() async => (await heard()).any((r) => r['source'] == 'talk'), within: const Duration(minutes: 3)), isTrue,
      reason: 'the live talk landed as a heard row:\n${s.log}');
  final taps = ((await l.get('/v1/taps'))['taps'] as List).cast<Json>();
  expect(taps.where((t) => t['how'] == 'omi' && t['stretch_id'] != null), hasLength(1), reason: 'the double-tap is in the stretch it was made in');
  await omi.range(false);
  expect(await until(() => !m.link.omiConnected), isTrue);
  final stored = await omi.talk([
    {'speaker': 'a', 'text': 'the gravel comes on wednesday', 'pause_ms': 0},
  ]) as Json;
  await Future<void>.delayed(Duration(milliseconds: (stored['duration_ms'] as int) + 1500));
  await omi.range(true);
  expect(await until(() async => (await heard()).where((r) => r['source'] == 'talk').length >= 2, within: const Duration(minutes: 3)), isTrue,
      reason: 'the stored talk synced and landed:\n${s.log}');

  // An Omi question in Chat: the agent loads the omi skill from its line in the band, and the
  // reading the server builds carries the Omi's live state as the app last reported it (the
  // program's own wiring of the skill to the API's Omi state, n.tools D13).
  await say(l, 'how much battery is on my omi?');
  bool liveRead(Object? r) {
    final body = utf8.decode(base64.decode((r as Json)['body'] as String));
    return body.contains('omi@') && body.contains(r'\"model\":\"Omi CV 1\"') && body.contains(r'\"battery\":100');
  }

  expect(await until(() async => ((await s.control('model', '/control/requests')) as List).any(liveRead), within: const Duration(seconds: 90)), isTrue,
      reason: "the omi skill's reading carries the live state the app reported:\n${s.log}");

  // The owner's word, and the agent's turn on it.
  await say(l, 'hold them till monday');
  expect(await until(() => m.thread.any((e) => e['type'] == 'draft'), within: const Duration(seconds: 90)), isTrue, reason: 'the agent drafted a step with heard rows in view:\n${s.log}');
  final q = m.thread.lastWhere((e) => e['type'] == 'question');
  final talkRow = (await heard()).firstWhere((r) => r['source'] == 'talk');
  await s.control('model', '/control/script',
      _script(tap: taps.first['id'] as String, speaker: ((talkRow['lines'] as List).first as Json)['speaker'] as String));
  await say(l, 'the second voice is dale', quote: Quote('question', '${q['question_id']}', q['text'] as String, who: 'question', tone: 'yellow'));
  Future<List<Json>> entry() async => ((await l.get('/v1/today'))['entry'] as List).cast<Json>();
  expect(await until(() async => (await entry()).length == 2, within: const Duration(seconds: 90)), isTrue, reason: 'the agent wrote the entry:\n${s.log}');
  final line = (await entry()).first;
  await say(l, 'yes, dale quoted the culvert pipe', quote: Quote('line', line['id'] as String, line['text'] as String, who: 'heard', tone: 'yellow'));
  expect(await until(() async => (((await l.get('/v1/open'))['questions'] as List?) ?? const []).isNotEmpty, within: const Duration(seconds: 90)),
      isTrue, reason: 'the question asked after the last message stays open:\n${s.log}');

  // A tap made in the app on a heard line, and its note.
  await m.makeTap(((talkRow['lines'] as List).last as Json)['at'] as String, {'kind': 'heard', 'id': talkRow['id']});
  expect(await until(() async => ((await l.get('/v1/taps'))['taps'] as List).length == 2), isTrue);
  final appTap = ((await l.get('/v1/taps'))['taps'] as List).cast<Json>().firstWhere((t) => t['how'] == 'app');
  await m.link.outbox.add('PATCH', '/v1/taps/${appTap['id']}', {'note': 'ask about the culvert pipe'});

  // This week: a candidate whose pages differ waits; approved, it is ready to deploy.
  await signed(api, l.signer, '/v1/admin/deploy', {'candidate': await _candidate()});
  expect(await until(() async => _brief(await _week(l)).any((b) => '${b['id']}'.startsWith('d'))), isTrue, reason: 'the difference waits in the brief:\n${s.log}');
  final d = _brief(await _week(l)).firstWhere((b) => '${b['id']}'.startsWith('d'));
  await signed(api, l.signer, '/v1/admin/approve', {'item': d['id']});
  expect(await until(() async => _brief(await _week(l)).any((b) => b['state'] == 'ready')), isTrue, reason: 'approved, the candidate is ready to deploy');
  await signed(api, l.signer, '/v1/admin/skip', {'item': _brief(await _week(l)).firstWhere((b) => b['lane'] == 'security')['id']});

  // The door (PL-10): opened by the phone's signed act, then a message through it as Claude's
  // connector sends one; the exchange stands in the thread with `via: "door"`. Left open, so
  // its card lists the URL.
  final door = await signed(api, l.signer, '/v1/admin/door', {'door': 'open'}) as Json;
  final result = await callDoor('${door['url']}', '${door['token']}', 'what did dale quote for the culvert pipe');
  expect(result['isError'], isNot(true), reason: 'the door answered: $result\n${s.log}');
  expect(
      await until(() => m.thread.any((e) => e['type'] == 'message' && e['from'] == 'agent' && e['via'] == 'door'), within: const Duration(seconds: 90)),
      isTrue,
      reason: 'the exchange through the door is in the thread, marked as come through it:\n${s.log}');
  await until(() => l.m.link.outbox.items.isEmpty);
  return l;
}

/// One call of the door's one tool as Claude's custom connector makes it: an MCP `tools/call`
/// over streamable HTTP, the token as its bearer; the tool's result. A stateless server
/// takes the call without an initialize (go-sdk v1.8.0 serveStateless).
Future<Json> callDoor(String url, String token, String text) async {
  final c = HttpClient();
  try {
    final req = await c.postUrl(Uri.parse(url));
    req.headers
      ..set('Authorization', 'Bearer $token')
      ..set('Content-Type', 'application/json')
      ..set('Accept', 'application/json, text/event-stream');
    req.write(jsonEncode({
      'jsonrpc': '2.0', 'id': 1, 'method': 'tools/call',
      'params': {'name': 'message', 'arguments': {'text': text}},
    }));
    final res = await req.close();
    final body = await res.transform(utf8.decoder).join();
    expect(res.statusCode, 200, reason: body);
    // One JSON body, or an event stream whose data lines carry the messages.
    final messages = res.headers.contentType?.mimeType == 'text/event-stream'
        ? [for (final line in LineSplitter.split(body)) if (line.startsWith('data:')) line.substring(5).trim()]
        : [body];
    final answer = messages.map(jsonDecode).whereType<Json>().lastWhere((x) => x['id'] == 1);
    expect(answer['result'], isA<Json>(), reason: '$answer');
    return answer['result'] as Json;
  } finally {
    c.close();
  }
}

/// Reads every projection the app reads, keyed as FakeApi routes are.
Future<void> readAll(Lived l) async {
  final r = l.routes;
  for (final p in const ['/v1/version', '/v1/thread', '/v1/today', '/v1/days', '/v1/taps', '/v1/open', '/v1/week', '/v1/setup']) {
    r['GET $p'] = await l.get(p);
  }
  for (final d in ((r['GET /v1/days'] as Json)['days'] as List).cast<Json>()) {
    r['GET /v1/days/${d['date']}'] = await l.get('/v1/days/${d['date']}');
  }
  for (final t in ((r['GET /v1/taps'] as Json)['taps'] as List).cast<Json>()) {
    r['GET /v1/taps/${t['id']}'] = await l.get('/v1/taps/${t['id']}');
  }
  r['GET /v1/search'] = await l.get('/v1/search', {'q': 'culvert'});
  // The release's Omi firmware package, answered to the bootloader the day's Omi serves.
  r['GET /v1/firmware'] = await l.get('/v1/firmware', {'bootloader': l.m.link.omi!.bootloader!});
}

String pretty(Object? v) => const JsonEncoder.withIndent('  ').convert(v);

/// The app's screens over the day's real answers: the day and its heard page by their
/// real ids, the Omi page with the server's own omi event, and its firmware card with the
/// server's own package.
Map<String, Screen> realScreens(Lived l) {
  final date = ((l.routes['GET /v1/days'] as Json)['days'] as List).cast<Json>().first['date'] as String;
  final omi = l.events.lastWhere((e) => e['type'] == 'omi');
  return {
    ...screens,
    'Omi': (
      () => const Shell(),
      (m) => m
        ..on(omi)
        ..setTab(3)
    ),
    // A linked Omi running the stock build of the revision the server's package is built
    // from, on a bootloader the package names: the card offers that package.
    'Omi, firmware': (
      () => const Shell(),
      (m) {
        final package = l.routes['GET /v1/firmware']! as Json;
        final version = package['firmware'] as String;
        final (_, stock) = signedImage(version, List.generate(5000, (i) => i * 5 & 0xFF));
        final t = MemTransport(firmware: version)..boot = bootIdentity((package['bootloaders'] as List).first as String);
        // Its storage holds nothing: an empty ring, answered at once.
        t.onStorage = (c) {
          if (c[0] == cmdRingInfo) t.notify(storageData, (ByteData(32)..setUint8(0, notifyInfo)).buffer.asUint8List());
        };
        MemSmp(t, running: stock, runningVersion: version);
        m.link.attachOmi(t);
        m
          ..on(omi)
          ..setTab(3);
      }
    ),
    'Day page': (() => DayPage(date), null),
    'Heard': (() => HeardPage(date), null),
  };
}
