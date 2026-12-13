package org.plebian.app

import android.content.Context
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.os.Handler
import android.os.Looper
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.EventChannel
import org.json.JSONArray
import org.json.JSONObject
import java.net.Inet4Address
import java.net.NetworkInterface

/**
 * The phone's network for the app's tailnet node (app/tailnet). Android gives an app no
 * netlink and no /proc/net, so the node cannot list interfaces or see a change itself
 * (as the Tailscale Android app, it is told): on every change of the default network
 * this sends, over the event channel, the interfaces from java.net.NetworkInterface
 * with the default network's interface name and gateway from its LinkProperties, as
 * the JSON the library's set_interfaces takes, and the routes of every VPN network the
 * app can use ("vpn"). Dart hands it to the node and pokes it, and gives the routes to
 * the choke point, which lets a tailnet address the node does not carry take the
 * ordinary route only where a VPN (the Tailscale app) routes it.
 */
object TailnetNetwork {
    const val CHANNEL = "org.plebian.app/network"

    fun attach(context: Context, messenger: BinaryMessenger) {
        val cm = context.applicationContext.getSystemService(ConnectivityManager::class.java)
        val main = Handler(Looper.getMainLooper())
        EventChannel(messenger, CHANNEL).setStreamHandler(object : EventChannel.StreamHandler {
            var callback: ConnectivityManager.NetworkCallback? = null

            override fun onListen(arguments: Any?, events: EventChannel.EventSink) {
                // Callbacks arrive on ConnectivityManager's thread; the sink is the main thread's.
                fun send() {
                    val json = read(cm)
                    main.post { events.success(json) }
                }
                callback = object : ConnectivityManager.NetworkCallback() {
                    override fun onAvailable(network: Network) = send()
                    override fun onLost(network: Network) = send()
                    override fun onLinkPropertiesChanged(network: Network, lp: LinkProperties) = send()
                    override fun onCapabilitiesChanged(network: Network, caps: NetworkCapabilities) = send()
                }
                // The default network's callback also fires at once with the current one.
                cm.registerDefaultNetworkCallback(callback!!)
                send()
            }

            override fun onCancel(arguments: Any?) {
                callback?.let { cm.unregisterNetworkCallback(it) }
                callback = null
            }
        })
    }

    /** The JSON app/tailnet's set_interfaces takes (ifaces.go Network), plus "vpn". */
    fun read(cm: ConnectivityManager): String {
        val ifaces = JSONArray()
        val all = try {
            NetworkInterface.getNetworkInterfaces()?.toList().orEmpty()
        } catch (e: java.net.SocketException) {
            emptyList()
        }
        for (i in all) {
            val addrs = JSONArray()
            for (a in i.interfaceAddresses) {
                // An IPv6 address's text carries its scope ("%wlan0"), which a prefix has not.
                val ip = a.address?.hostAddress?.substringBefore('%') ?: continue
                addrs.put("$ip/${a.networkPrefixLength}")
            }
            ifaces.put(
                JSONObject()
                    .put("name", i.name)
                    .put("index", i.index)
                    .put("mtu", runCatching { i.mtu }.getOrDefault(0))
                    .put("up", runCatching { i.isUp }.getOrDefault(false))
                    .put("loopback", runCatching { i.isLoopback }.getOrDefault(false))
                    .put("p2p", runCatching { i.isPointToPoint }.getOrDefault(false))
                    .put("multicast", runCatching { i.supportsMulticast() }.getOrDefault(false))
                    .put("addrs", addrs),
            )
        }
        val lp = cm.activeNetwork?.let { cm.getLinkProperties(it) }
        // The default route's gateway, IPv4 first, as the monitor's gateway is (netmon
        // likelyHomeRouterIP).
        val gateways = lp?.routes.orEmpty().filter { it.isDefaultRoute && it.hasGateway() }.mapNotNull { it.gateway }
        val gw = (gateways.firstOrNull { it is Inet4Address } ?: gateways.firstOrNull())?.hostAddress?.substringBefore('%')
        // getAllNetworks: deprecated from API 31 for callbacks, still the one call that
        // lists every network at once; minSdk is 29.
        @Suppress("DEPRECATION")
        val nets = cm.allNetworks
        val vpn = JSONArray()
        for (n in nets) {
            if (cm.getNetworkCapabilities(n)?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) != true) continue
            cm.getLinkProperties(n)?.routes?.forEach { vpn.put(it.destination.toString()) }
        }
        return JSONObject()
            .put("interfaces", ifaces)
            .put("default", lp?.interfaceName ?: "")
            .put("gateway", gw ?: "")
            .put("vpn", vpn)
            .toString()
    }
}
