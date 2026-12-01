// The JSON shapes on the seam between app and server: every path in a body with the
// types seen there, and the endpoints server/api/API.md names. The seam drivers compare
// the app's fixtures with what the real server answers, and the app's calls with the
// endpoints the API has.
import 'dart:io';

/// The JSON type of [v]: null, bool, num, string, map or list.
String jsonType(Object? v) => switch (v) {
      null => 'null',
      bool() => 'bool',
      num() => 'num',
      String() => 'string',
      Map() => 'map',
      List() => 'list',
      _ => v.runtimeType.toString(),
    };

/// Every path in [v] with the types seen there. A list's elements share one path, `[]`;
/// an element that is an event (a map with a string `type`) has its own, `[type=draft]`,
/// so one event's fields are never answered by another's.
Map<String, Set<String>> shapes(Object? v, [String at = r'$', Map<String, Set<String>>? into]) {
  final out = into ?? <String, Set<String>>{};
  (out[at] ??= {}).add(jsonType(v));
  if (v is Map) {
    for (final e in v.entries) {
      shapes(e.value, '$at.${e.key}', out);
    }
  } else if (v is List) {
    for (final e in v) {
      shapes(e, e is Map && e['type'] is String ? '$at[type=${e['type']}]' : '$at[]', out);
    }
  }
  return out;
}

/// Merges [b] into [a].
Map<String, Set<String>> merge(Map<String, Set<String>> a, Map<String, Set<String>> b) {
  for (final e in b.entries) {
    (a[e.key] ??= {}).addAll(e.value);
  }
  return a;
}

/// Where [fixture] departs from [real]: a path the server never sends, a type it never
/// sends there, or a path the server sends that the fixture never shows.
List<String> drift(String route, Map<String, Set<String>> fixture, Map<String, Set<String>> real) => [
      for (final e in fixture.entries)
        if (!real.containsKey(e.key))
          '$route: the fixture has ${e.key}, which the server never sends'
        else if (!real[e.key]!.containsAll(e.value))
          '$route: the fixture has ${e.key} as ${e.value.join('|')}, the server sends ${real[e.key]!.join('|')}',
      for (final k in real.keys)
        if (!fixture.containsKey(k)) '$route: the server sends $k, which the fixture never shows',
    ];

/// One endpoint as API.md names it: `POST /v1/taps/{id}`.
class Endpoint {
  Endpoint(this.method, this.path) : _re = RegExp('^${path.replaceAll(RegExp(r'\{[^}]*\}'), '[^/]+')}\$');
  final String method, path;
  final RegExp _re;
  bool matches(String method, String path) => method == this.method && _re.hasMatch(path);
  @override
  String toString() => '$method $path';
}

/// Every endpoint server/api/API.md names (the app's only surface on the server).
List<Endpoint> apiEndpoints([String file = '../server/api/API.md']) {
  final seen = <String>{};
  return [
    for (final m in RegExp(r'`(GET|POST|PATCH|PUT|DELETE) (/v1/[^`?\s]*)').allMatches(File(file).readAsStringSync()))
      if (seen.add('${m[1]} ${m[2]}')) Endpoint(m[1]!, m[2]!),
  ];
}

/// The text frames API.md lets the app send on the live view, each as its fields with the
/// values a field is limited to (null: any value): `{"type": {"take", "give"}}`.
List<Map<String, Set<String>?>> liveFrames([String file = '../server/api/API.md']) {
  final line = File(file).readAsLinesSync().firstWhere((l) => l.contains('/v1/browser/live'));
  final frames = line.substring(line.indexOf('App → server text frames:'));
  return [
    for (final f in RegExp(r'`(\{[^`]*\})`').allMatches(frames))
      {
        for (final k in RegExp(r'"(\w+)"(\s*:\s*((?:"[^"]*"\s*\|?\s*)+))?').allMatches(f[1]!))
          k[1]!: k[3] == null ? null : {for (final v in RegExp(r'"([^"]*)"').allMatches(k[3]!)) ...v[1]!.split('|')},
      },
  ];
}

/// Whether [frame] is one of [frames]: the same fields, each within its values.
bool isFrame(Map frame, List<Map<String, Set<String>?>> frames) => frames.any((f) =>
    f.keys.toSet().containsAll(frame.keys) &&
    frame.keys.toSet().containsAll(f.keys) &&
    f.entries.every((e) => e.value == null || e.value!.contains('${frame[e.key]}')));

/// The endpoint [method] [path] is, or null when API.md names none.
Endpoint? endpointOf(List<Endpoint> api, String method, String path) {
  final p = Uri.parse(path).path;
  for (final e in api) {
    if (e.matches(method, p)) return e;
  }
  return null;
}
