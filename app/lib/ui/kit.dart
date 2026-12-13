// The look from docs/design/conventions.md: the tuned settings, the grid, the
// colours that carry meaning, the one typeface's roles, the motion unit, the
// stamp formats, and the one control every screen is built from.
import 'dart:math';

import 'package:material_ui/material_ui.dart';

import '../strings.dart';

/// The owner's tuned values: the design reference's own defaults, each named
/// as its prop there (docs/design/reference/App.dc.html data-props;
/// conventions: Light and material, "Tuned values to carry over"). The day
/// cycle runs a day in 48 s from 05:00; the hour is the light when it does
/// not. Everything derived below reads them; none is picked here. The app
/// holds one, [look]: the class is closed to other libraries and only a test
/// may construct another.
final class Look {
  @visibleForTesting
  const Look({
    this.density = 100,
    this.transition = .45,
    this.curl = 120,
    this.towerHeight = 76,
    this.sunDistance = 850,
    this.lampSize = 50,
    this.glassOpacity = 0,
    this.shadowColor = 40,
    this.shadowPixel = 2,
    this.liveClock = false,
    this.hour = 5.25,
    this.cycleDay = true,
    this.latitude = 1,
  });
  final double density, transition, curl, towerHeight, sunDistance, lampSize, glassOpacity, shadowColor, shadowPixel, hour, latitude;
  final bool liveClock, cycleDay;

  double get _d => (density / 100).clamp(0, 1).toDouble();

  /// Gap between stacked boxes: 16 at density 0 down to the rim at 100.
  double get gap => 16 - _d * (16 - G.rim);

  /// TEXT line height: 1.55 at density 0 down to 1.30 at 100.
  double get lh => 1.55 - _d * (1.55 - 1.30);

  /// The motion unit T.
  Duration get t => Duration(microseconds: (transition * 1e6).round());
}

// shortcut: the tuned values are fixed in the app; storing the owner's own
// values needs a settings record on the phone or server (gap G050).
const look = Look();

/// The grid (conventions: Grid and measures), in logical px.
abstract final class G {
  static const rim = 6.0;
  static const circle = 36.0, back = 40.0;
  static const row = circle + 2 * rim; // 48: fields, toggles, the composer, doors
  static const inset = rim + 12; // 18: text from a bubble's edge
  static const inner = inset - rim; // 12: text inside a box nested in the rim
  static const squareH = 11.0, squareV = 8.0;
  static const margin = 14.0, nav = 40.0;
  static const top = margin + nav + margin; // 68
  static const bottom = 32.0;
  static const chatBottom = row + 2 * margin; // 76
  static const mark = 6.0, dot = 6.0, badge = 13.0;
  static const agent = .86, owner = .80;
  static const kvCol = 14.0, kvRow = 5.0;
  static const icon = 18.0, gear = 15.0;

  /// A line under another inside a box (a message's STAMP sits 2 below its TEXT).
  static const line = 2.0;

  /// Room a text box keeps on its right for n circles.
  static double reserve(int n) => n <= 0 ? 0 : n * circle + (n - 1) * rim;
}

/// What a box is: whose words, or what state (conventions: Colour carries meaning).
enum Kind { clear, orange, blue, green, yellow, red, vivid }

abstract final class K {
  static const clear = Color(0xFFF5F5F5); // Plebian's words; neutral records and headers
  static const orange = Color(0xFFFFCFB8); // your past words
  static const blue = Color(0xFFCCE3F1); // heard
  static const green = Color(0xFFCCF4DD); // stands: approved, kept, an open container
  static const yellow = Color(0xFFFEFFC8); // pending: waiting on you
  static const red = Color(0xFFFFC0B4); // rejected
  static const vivid = Color(0xFFFF6600); // what you are operating now
  static const slab = Color(0xFF49637C); // controls you operate
  static const live = Color(0xFF00E05A); // a device is connected
  static const ink = Color(0xFF000000);
  static const ground = Color(0xFFECECEC);
  static const half = Color(0x80000000); // keys, secondary values, placeholders
  static const white = Color(0xFFFFFFFF);
  static const dim = Color(0x9EFFFFFF); // inactive nav labels, 62%

  /// The slab's 125° stops.
  static const slabStops = [Color(0xFF848DB3), Color(0xFF5D739B), Color(0xFF49637C), Color(0xFF3B555A), Color(0xFF2D4839)];
  static const slabAt = [0.0, .30, .55, .78, 1.0];
}

extension KindColor on Kind {
  Color get color => switch (this) {
        Kind.clear => K.clear,
        Kind.orange => K.orange,
        Kind.blue => K.blue,
        Kind.green => K.green,
        Kind.yellow => K.yellow,
        Kind.red => K.red,
        Kind.vivid => K.vivid,
      };
}

/// The type roles of Plebian Dial Wide, regular only (conventions: Type).
abstract final class T {
  static const family = 'Plebian Dial Wide';
  static const _fallback = ['monospace'];
  static TextStyle _s(double size, double height, double ls, Color color) => TextStyle(
        fontFamily: family,
        fontFamilyFallback: _fallback,
        fontSize: size,
        height: height,
        letterSpacing: ls,
        color: color,
        fontWeight: FontWeight.w400,
        fontStyle: FontStyle.normal,
        leadingDistribution: TextLeadingDistribution.even,
      );

  /// TEXT: all content, whoever said it.
  static TextStyle text({Color color = K.ink}) => _s(13, look.lh, 0, color);

  /// LAB: labels, tags, status words, keys, metadata, nav labels (uppercase).
  static TextStyle lab({Color color = K.ink}) => _s(9, 1.2, 1.1, color);

  /// TITLE: page-header names (uppercase).
  static TextStyle title({Color color = K.ink}) => _s(12, 1.2, 2, color);

  /// STAMP: times, dates, sources, URLs (uppercase); the smallest text.
  static TextStyle stamp({Color color = K.ink}) => _s(7, 1.2, 1.1, color);

  /// The wordmark: "plebian", lowercase, in the nav.
  static TextStyle wordmark() => _s(13, 1, 0, K.white);

  /// A single-line label centred in a fixed-height control: the font's
  /// metrics centre capitals in a line box of height 1.
  static TextStyle trimmed(TextStyle s) => s.copyWith(height: 1);
}

/// TEXT, as written.
class Body extends StatelessWidget {
  const Body(this.text, {super.key, this.color = K.ink, this.maxLines});
  final String text;
  final Color color;
  final int? maxLines;
  @override
  Widget build(BuildContext context) =>
      Text(text, style: T.text(color: color), maxLines: maxLines, overflow: maxLines == null ? null : TextOverflow.ellipsis);
}

/// LAB: uppercase by construction.
class Lab extends StatelessWidget {
  const Lab(this.text, {super.key, this.color = K.ink, this.trim = false});
  final String text;
  final Color color;
  final bool trim;
  @override
  Widget build(BuildContext context) => Text(text.toUpperCase(), style: trim ? T.trimmed(T.lab(color: color)) : T.lab(color: color));
}

/// STAMP: uppercase by construction.
class Stamp extends StatelessWidget {
  const Stamp(this.text, {super.key, this.color = K.ink});
  final String text;
  final Color color;
  @override
  Widget build(BuildContext context) => Text(text.toUpperCase(), style: T.stamp(color: color));
}

/// TITLE: uppercase by construction; a page's name.
class Heading extends StatelessWidget {
  const Heading(this.text, {super.key});
  final String text;
  @override
  Widget build(BuildContext context) =>
      Semantics(header: true, child: Text(text.toUpperCase(), style: T.title(), overflow: TextOverflow.ellipsis));
}

/// Motion (conventions: Motion). T is the tuned transition; travel scales
/// with the square root of distance over the viewport width. With reduced
/// motion every animation becomes a short fade (n.app guarantee).
abstract final class M {
  static const small = Duration(milliseconds: 350); // chevrons, the pill, back
  static const pop = Duration(milliseconds: 250), popFade = Duration(milliseconds: 200); // pop-in circles
  static const fade = popFade; // reduced motion: the conventions' shortest fade
  static const sweep = Smoothstep();
  static bool reduced(BuildContext c) => MediaQuery.maybeDisableAnimationsOf(c) ?? false;
  static Duration t(BuildContext c) => reduced(c) ? fade : look.t;
  static Duration ui(BuildContext c, Duration d) => reduced(c) ? fade : d;
  static Duration travel(BuildContext c, double d) {
    if (reduced(c)) return fade;
    final vw = MediaQuery.maybeSizeOf(c)?.width ?? 390;
    return look.t * sqrt(min(1, max(0, d) / vw));
  }
}

/// u²(3 − 2u): the colour sweep's easing.
class Smoothstep extends Curve {
  const Smoothstep();
  @override
  double transformInternal(double t) => t * t * (3 - 2 * t);
}

ThemeData theme() => ThemeData(
      useMaterial3: true,
      colorScheme: ColorScheme.fromSeed(seedColor: K.slab, surface: K.ground),
      fontFamily: T.family,
      scaffoldBackgroundColor: Colors.transparent,
      splashFactory: NoSplash.splashFactory,
      textSelectionTheme: const TextSelectionThemeData(cursorColor: K.ink, selectionColor: K.half),
    );

// --- Times (conventions: Stamp format) -------------------------------------------

DateTime? when(Object? s) => s is String ? DateTime.tryParse(s)?.toLocal() : null;
String pad2(int n) => n.toString().padLeft(2, '0');

/// 24-hour time: 07:02.
String hm(Object? at) {
  final t = at is DateTime ? at : when(at);
  return t == null ? '' : '${pad2(t.hour)}:${pad2(t.minute)}';
}

String dow(DateTime t) => S.dows[t.weekday - 1];

/// Time first, then the date: 07:02 · Sun Nov 15 (uppercased by STAMP).
String stamp(Object? at) {
  final t = at is DateTime ? at : when(at);
  return t == null ? '' : '${hm(t)}${S.dot}${dow(t)} ${S.months[t.month - 1]} ${t.day}';
}

/// A message's STAMP line: its time, then its source after it when the owner sent it through
/// the door (`via: "door"`; conventions: `07:02 · CLAUDE`, as a tap's line names how it was
/// made). The agent's answers stand like any other (PL-01), whatever `via` they carry.
String sourced(String time, Map<String, dynamic> e) =>
    e['via'] == 'door' && e['from'] == 'owner' ? '$time${S.dot}${S.claude}' : time;

/// A date that stands alone: Nov 15 2026 (a key's expiry).
String longDate(DateTime t) => '${S.months[t.month - 1]} ${t.day} ${t.year}';

/// Where the date is known from context: 14:09 · Sun.
String hmDow(Object? at) {
  final t = at is DateTime ? at : when(at);
  return t == null ? '' : '${hm(t)}${S.dot}${dow(t)}';
}

DateTime? dateOf(Object? ymd) => ymd is String ? DateTime.tryParse(ymd) : null;
String weekday(Object? ymd) => dateOf(ymd) == null ? '' : S.weekdays[dateOf(ymd)!.weekday - 1];
String monthDay(Object? ymd) => dateOf(ymd) == null ? '' : '${S.months[dateOf(ymd)!.month - 1]} ${dateOf(ymd)!.day}';
String ymd(DateTime t) => '${t.year}-${pad2(t.month)}-${pad2(t.day)}';

// --- Controls ---------------------------------------------------------------------

/// Every control in the app: a spoken label and an effect are required, so a
/// control without either cannot be built.
class Act extends StatelessWidget {
  const Act({super.key, required this.label, required this.onTap, this.onLongPress, this.selected, this.expanded, this.shape, required this.child});
  final String label;
  final VoidCallback onTap;
  final VoidCallback? onLongPress;
  final bool? selected, expanded;
  final ShapeBorder? shape;
  final Widget child;

  @override
  Widget build(BuildContext context) => Semantics(
        button: true,
        selected: selected,
        expanded: expanded,
        label: label,
        onTap: onTap,
        onLongPress: onLongPress,
        excludeSemantics: true,
        child: InkWell(
          onTap: onTap,
          onLongPress: onLongPress,
          customBorder: shape,
          highlightColor: Colors.transparent,
          child: child,
        ),
      );
}
