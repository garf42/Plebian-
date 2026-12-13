package org.plebian.app

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/**
 * Starts LinkService (and with it the engine, the Omi link, the server link and the
 * tailnet node) when the phone has booted and the owner has unlocked it, and when the
 * app has been updated, so audio lands with nothing switched on. Both broadcasts are
 * exemptions from Android 12's limits on starting a foreground service from the
 * background, and connectedDevice is not among the types Android 15 forbids a
 * BOOT_COMPLETED receiver to start (dataSync, camera, mediaPlayback, phoneCall,
 * mediaProjection, microphone; developer.android.com, fgs restrictions-bg-start and
 * Android 15 behavior changes).
 */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        when (intent.action) {
            Intent.ACTION_BOOT_COMPLETED, Intent.ACTION_MY_PACKAGE_REPLACED ->
                context.startForegroundService(Intent(context, LinkService::class.java))
        }
    }
}
