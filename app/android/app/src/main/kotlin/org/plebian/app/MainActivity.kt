package org.plebian.app

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.PowerManager
import android.provider.Settings
import io.flutter.embedding.android.FlutterFragmentActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.embedding.engine.FlutterEngineCache
import io.flutter.embedding.engine.FlutterShellArgs
import io.flutter.embedding.engine.dart.DartExecutor
import io.flutter.plugin.common.MethodChannel

/**
 * One Flutter engine for the process, cached so it outlives the activity:
 * LinkService keeps the process (and so the Omi and server links running in
 * this engine) alive with the app closed. The activity only attaches to it.
 */
object Engine {
    const val ID = "main"

    fun ensure(context: Context, args: Array<String> = emptyArray()): FlutterEngine {
        FlutterEngineCache.getInstance().get(ID)?.let { return it }
        val app = context.applicationContext
        val engine = FlutterEngine(app, args)
        MethodChannel(engine.dartExecutor.binaryMessenger, "org.plebian.app/service").setMethodCallHandler { call, result ->
            when (call.method) {
                "start" -> {
                    app.startForegroundService(Intent(app, LinkService::class.java))
                    result.success(null)
                }
                // The system's own request to leave Plebian out of battery optimization, as
                // Omi's app makes it (ForegroundUtil.requestPermissions): the OS then neither
                // stops the links in the background nor refuses LinkService's sticky restart
                // (an exemption from Android 12's background start limits).
                "unrestricted" -> {
                    val power = app.getSystemService(PowerManager::class.java)
                    if (!power.isIgnoringBatteryOptimizations(app.packageName)) {
                        app.startActivity(
                            Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:${app.packageName}"))
                                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
                        )
                    }
                    result.success(null)
                }
                // App-private storage Auto Backup leaves out: the tailnet node's state and
                // socket, so a restored backup never clones the phone's tailnet identity.
                "noBackupDir" -> result.success(app.noBackupFilesDir.absolutePath)
                // Opened in the phone's browser: "view", a change's hands-on link (its issue, or
                // its mechanic's remote session), https only; "join", the tailnet node's login
                // URL, also plain http from a control server that serves it so.
                "view", "join" -> {
                    val url = call.arguments as? String
                    val scheme = url?.let { Uri.parse(it).scheme }
                    if (url == null || !(scheme == "https" || (call.method == "join" && scheme == "http"))) {
                        result.error("link", "not a web link", null)
                    } else {
                        try {
                            app.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                            result.success(null)
                        } catch (e: android.content.ActivityNotFoundException) {
                            result.error("link", "no app opens the link", null)
                        }
                    }
                }
                else -> result.notImplemented()
            }
        }
        // The phone's network for the tailnet node, before main() listens for it.
        TailnetNetwork.attach(app, engine.dartExecutor.binaryMessenger)
        engine.dartExecutor.executeDartEntrypoint(DartExecutor.DartEntrypoint.createDefault())
        FlutterEngineCache.getInstance().put(ID, engine)
        return engine
    }
}

// FlutterFragmentActivity: biometric_signature shows BiometricPrompt from a FragmentActivity.
class MainActivity : FlutterFragmentActivity() {
    override fun getCachedEngineId(): String {
        Engine.ensure(this, FlutterShellArgs.fromIntent(intent).toArray())
        return Engine.ID
    }

    override fun shouldDestroyEngineWithHost(): Boolean = false
}
