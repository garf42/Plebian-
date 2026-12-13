// Plebian on the phone. The engine running this outlives the screen: the
// Android foreground service keeps it (and the Omi and server links) alive
// with the app closed.
import 'dart:async';
import 'dart:io';

import 'package:flutter/foundation.dart' show LicenseEntryWithLineBreaks, LicenseRegistry;
import 'package:flutter/services.dart' show rootBundle;
import 'package:material_ui/material_ui.dart';
import 'package:path_provider/path_provider.dart';

import 'api.dart';
import 'device/transport.dart';
import 'link.dart';
import 'model.dart';
import 'node.dart';
import 'services.dart';
import 'strings.dart';
import 'ui/admin.dart';
import 'ui/kit.dart';
import 'ui/shape.dart';
import 'ui/shell.dart';
import 'ui/stage.dart';

/// Set by the build to drive the Omi simulator instead of the radio.
const omiSim = String.fromEnvironment('OMI_SIM');

/// Everything the app takes from the phone; tests pass stand-ins.
class Boot {
  Boot({
    required this.vault,
    required this.signer,
    required this.dir,
    required this.notifier,
    required this.player,
    this.apiFor = _http,
    this.sim,
    this.scan,
    this.radio,
    this.service = LinkService.start,
    this.node,
  });
  final Vault vault;
  final Signer signer;
  final Future<Directory> Function() dir;
  final Notifier notifier;
  final Player player;
  final Api Function(Uri base, String token) apiFor;
  final Uri? sim;
  final Stream<(String, String)> Function()? scan;
  final DeviceTransport Function(String id)? radio;
  final Future<void> Function() service;

  /// The app's own tailnet node, installed before any client was made.
  final PhoneNode? node;

  static Api _http(Uri base, String token) => HttpApi(base, token);

  /// The paired app: the links started, the Omi resumed, the service up.
  Future<AppModel?> open() async {
    final server = await vault.read('server'), token = await vault.read('token');
    if (server == null || token == null) return null;
    final api = apiFor(Uri.parse(server), token);
    final link = Link(api: api, dir: await dir(), notifier: notifier);
    final omi = OmiPairing(link, vault, sim: sim, scan: scan, radio: radio);
    final m = AppModel(api: api, link: link, signer: signer, omi: omi, player: player, vault: vault);
    await m.load();
    await link.start();
    unawaited(omi.resume());
    await service();
    return m;
  }
}

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final vault = SecureVault();
  // The one choke point first: no client or WebSocket exists before it (C8).
  final node = await PhoneNode.install(vault);
  unawaited(Stage.load());
  // The face's licence travels with it (SIL OFL 1.1, with its modification log).
  LicenseRegistry.addLicense(() async* {
    const dir = 'assets/fonts/plebian_dial_wide';
    final text = '${await rootBundle.loadString('$dir/OFL.md')}\n${await rootBundle.loadString('$dir/FONTLOG.md')}';
    yield LicenseEntryWithLineBreaks(const [T.family], text);
  });
  late final PhoneNotifier notifier;
  AppModel? model;
  notifier = PhoneNotifier((p) => model?.opened(p));
  runApp(PlebianApp(
    boot: Boot(
      vault: vault,
      signer: KeystoreSigner(),
      dir: getApplicationSupportDirectory,
      notifier: notifier,
      player: PhonePlayer(),
      sim: omiSim.isEmpty ? null : Uri.parse(omiSim),
      node: node,
    ),
    onOpen: (m) async {
      model = m;
      await notifier.init();
    },
  ));
}

class PlebianApp extends StatefulWidget {
  const PlebianApp({super.key, required this.boot, this.onOpen, this.tuned = look});
  final Boot boot;
  final Future<void> Function(AppModel)? onOpen;

  /// The light's tuned values: the artifact's own unless a test holds them.
  final Look tuned;
  @override
  State<PlebianApp> createState() => _PlebianAppState();
}

class _PlebianAppState extends State<PlebianApp> {
  AppModel? _model;
  bool _ready = false;

  /// Every glass box on view, for the light and motion drawn over the screens.
  final _scene = Scene();

  @override
  void initState() {
    super.initState();
    _start();
  }

  Future<void> _start() async {
    AppModel? m;
    try {
      m = await widget.boot.open();
    } catch (_) {}
    if (!mounted) return;
    setState(() {
      _model = m;
      _ready = true;
    });
    if (m != null) await widget.onOpen?.call(m);
  }

  @override
  Widget build(BuildContext context) => root(
        scene: _scene,
        model: _model,
        vault: widget.boot.vault,
        signer: widget.boot.signer,
        node: widget.boot.node,
        home: _model != null
            ? const Shell()
            : !_ready
                ? const SizedBox.expand()
                : PairPage(onPaired: (_) => _start()),
        tuned: widget.tuned,
      );
}

/// The app's root, which the tests build too: what pairing needs, the model and
/// the stage (the lit ground, the shadows, the motion) sit above the navigator, so
/// a pushed page has them as the first page does.
Widget root({
  required Scene scene,
  required AppModel? model,
  required Vault vault,
  required Signer signer,
  PhoneNode? node,
  required Widget home,
  List<NavigatorObserver> observers = const [],
  required Look tuned,
}) =>
    MaterialApp(
      title: S.plebian,
      theme: theme(),
      debugShowCheckedModeBanner: false,
      navigatorObservers: observers,
      builder: (context, child) => Pairing(
        vault: vault,
        signer: signer,
        node: node,
        child: Scope(model: model, child: Stage(scene: scene, tuned: tuned, child: child!)),
      ),
      home: home,
    );
