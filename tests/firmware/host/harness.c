/* Omi's button state machine on the host: the firmware's own button.c (stock, or with
 * Plebian's patch) compiled into this file, with a fake haptic motor, a fake phone
 * connection and a fake button pin. It reads a script on stdin and prints what the
 * firmware did, one line each:
 *   in:  "connected 0|1", "press", "release", "wait MS" (the clock moves MS on, running
 *        each delayed work item the firmware queued at its due time: the button check
 *        every BUTTON_CHECK_INTERVAL, the double-tap's tap_work), "settle" (wait
 *        LONG_PRESS_TIME, the machine's longest window)
 *   out: "notify <code>/<bytes>" (a button notification reached the phone: its first
 *        byte, the code, and its length), "haptic <ms>", "poweroff"; at the end of the
 *        script, "refs <n>": connection references get_current_connection_ref() gave out
 *        and bt_conn_unref() has not taken back (Zephyr's bt_conn is reference counted; the
 *        pendant allows one connection, omi.conf CONFIG_BT_MAX_CONN=1, so a reference kept
 *        holds it)
 * No audio streams, as in Omi's simulator (sim/stubs.c at the tag: transport_audio_streaming
 * false, mic_capture_frame 0), so a double-tap's notification waits for no audio frame. */
#include <stdio.h>
#include <string.h>

#include BUTTON_C

struct device stub_device = {1};
bool is_off;

static struct bt_conn phone;
static int connected;
static int pin;
static int refs;

struct bt_conn *get_current_connection(void) { return connected ? &phone : NULL; }
struct bt_conn *get_current_connection_ref(void)
{
    if (!connected) return NULL;
    refs++;
    return &phone;
}
void bt_conn_unref(struct bt_conn *conn)
{
    (void) conn;
    refs--;
}
bool transport_audio_streaming(struct bt_conn *conn) { (void) conn; return false; }
uint32_t mic_capture_frame(void) { return 0; }
/* Called only from button_audio_frame, which the transport runs per audio frame: never here. */
uint32_t end_checkpoint_marker(bool submitted, uint16_t next_packet)
{
    (void) submitted;
    (void) next_packet;
    return 0;
}

int bt_gatt_notify(struct bt_conn *conn, const struct bt_gatt_attr *attr, const void *data, uint16_t len)
{
    (void) attr;
    if (conn != &phone || !connected) {
        printf("notify-without-link\n");
        return -ENOTCONN;
    }
    printf("notify %d/%u\n", ((const uint8_t *) data)[0], len); /* the code: an int's low byte, or the double-tap payload's first */
    return 0;
}

void play_haptic_milli(uint32_t duration) { printf("haptic %u\n", duration); }
void haptic_off(void) {}
int dock_wake_enter_system_off(bool button_still_held)
{
    (void) button_still_held;
    printf("poweroff\n");
    return 0;
}

ssize_t bt_gatt_attr_read(struct bt_conn *conn, const struct bt_gatt_attr *attr, void *buf, uint16_t buf_len,
                          uint16_t offset, const void *value, uint16_t value_len)
{
    (void) conn;
    (void) attr;
    if (offset > value_len) return -EINVAL;
    uint16_t n = value_len - offset < buf_len ? value_len - offset : buf_len;
    memcpy(buf, (const uint8_t *) value + offset, n);
    return n;
}
int bt_gatt_service_register(struct bt_gatt_service *svc) { (void) svc; return 0; }

bool device_is_ready(const struct device *dev) { return dev->ready; }
int pm_device_runtime_get(const struct device *dev) { (void) dev; return 0; }
int pm_device_runtime_put(const struct device *dev) { (void) dev; return 0; }
int gpio_pin_get_dt(const struct gpio_dt_spec *spec) { (void) spec; return pin; }
int gpio_pin_configure_dt(const struct gpio_dt_spec *spec, int flags) { (void) spec; (void) flags; return 0; }
int gpio_pin_interrupt_configure_dt(const struct gpio_dt_spec *spec, int flags) { (void) spec; (void) flags; return 0; }
void gpio_init_callback(struct gpio_callback *cb, gpio_callback_handler_t handler, uint32_t pin_mask)
{
    cb->handler = handler;
    cb->pin_mask = pin_mask;
}
int gpio_add_callback(const struct device *port, struct gpio_callback *cb) { (void) port; (void) cb; return 0; }
int gpio_remove_callback(const struct device *port, struct gpio_callback *cb) { (void) port; (void) cb; return 0; }

/* The clock (ms) and Zephyr's system work queue: pending items by due time, ties in
 * submission order, one at a time; a sleep in an item holds the queue while the clock moves. */
static int64_t now;
static struct k_work_delayable *queue;

int64_t k_uptime_get(void) { return now; }
int k_msleep(int32_t ms)
{
    now += ms;
    return 0;
}
int32_t k_sleep(k_timeout_t timeout)
{
    now += timeout.ticks;
    return 0;
}

static bool unqueue(struct k_work_delayable *dwork)
{
    for (struct k_work_delayable **p = &queue; *p; p = &(*p)->next) {
        if (*p == dwork) {
            *p = dwork->next;
            return true;
        }
    }
    return false;
}
static void enqueue(struct k_work_delayable *dwork, int64_t due)
{
    struct k_work_delayable **p = &queue;
    while (*p && (*p)->due <= due) p = &(*p)->next;
    dwork->due = due;
    dwork->next = *p;
    *p = dwork;
}
int k_work_reschedule(struct k_work_delayable *dwork, k_timeout_t delay)
{
    unqueue(dwork);
    enqueue(dwork, now + delay.ticks);
    return 1;
}
/* An item already pending keeps its due time. */
int k_work_schedule(struct k_work_delayable *dwork, k_timeout_t delay)
{
    for (struct k_work_delayable *p = queue; p; p = p->next) {
        if (p == dwork) return 0;
    }
    enqueue(dwork, now + delay.ticks);
    return 1;
}
static void run_until(int64_t until)
{
    while (queue && queue->due <= until) {
        struct k_work_delayable *dwork = queue;
        queue = dwork->next;
        if (now < dwork->due) now = dwork->due;
        dwork->handler(&dwork->work);
    }
    if (now < until) now = until;
}

void led_off(void) {}
void mic_off(void) {}
void transport_off(void) {}
void speaker_off(void) {}
void accel_off(void) {}
void sd_begin_shutdown(void) {}
bool is_sd_on(void) { return false; }
void app_sd_off(void) {}
void watchdog_feed(void) {}
int watchdog_deinit(void) { return 0; }
void lsm6dsl_time_prepare_for_system_off(void) {}

int main(void)
{
    char line[64];
    if (button_init() != 0) return 2;
    activate_button_work(); /* as main.c does after button_init() */
    while (fgets(line, sizeof line, stdin)) {
        int n;
        if (sscanf(line, "connected %d", &n) == 1) {
            connected = n;
        } else if (strncmp(line, "press", 5) == 0 || strncmp(line, "release", 7) == 0) {
            pin = line[0] == 'p';
            /* The pin's edge interrupt, as button_regist_callback registered it. */
            button_cb_data.handler(usr_btn.port, &button_cb_data, BIT(usr_btn.pin));
        } else if (sscanf(line, "wait %d", &n) == 1 || (strncmp(line, "settle", 6) == 0 && (n = LONG_PRESS_TIME))) {
            run_until(now + n);
        } else if (line[0] != '\n') {
            fprintf(stderr, "unknown command: %s", line);
            return 2;
        }
        fflush(stdout);
    }
    printf("refs %d\n", refs);
    return 0;
}
