/* Omi's button state machine on the host: the firmware's own button.c (stock, or with
 * Plebian's patch) compiled into this file, with a fake haptic motor, a fake phone
 * connection and a fake button pin. It reads a script on stdin and prints what the
 * firmware did, one line each:
 *   in:  "connected 0|1", "press", "release", "wait MS" (the button work item runs once
 *        per BUTTON_CHECK_INTERVAL ms, as the firmware schedules it), "settle" (wait
 *        LONG_PRESS_TIME, the machine's longest window)
 *   out: "notify <code>" (a button notification reached the phone), "haptic <ms>",
 *        "poweroff" */
#include <stdio.h>
#include <string.h>

#include BUTTON_C

struct device stub_device = {1};
bool is_off;

static struct bt_conn phone;
static int connected;
static int pin;

struct bt_conn *get_current_connection(void) { return connected ? &phone : NULL; }

int bt_gatt_notify(struct bt_conn *conn, const struct bt_gatt_attr *attr, const void *data, uint16_t len)
{
    (void) attr;
    (void) len;
    if (conn != &phone || !connected) {
        printf("notify-without-link\n");
        return -ENOTCONN;
    }
    printf("notify %d\n", ((const int *) data)[0]);
    return 0;
}

void play_haptic_milli(uint32_t duration) { printf("haptic %u\n", duration); }
void haptic_off(void) {}
void sys_poweroff(void) { printf("poweroff\n"); }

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

int k_work_reschedule(struct k_work_delayable *dwork, k_timeout_t delay) { (void) dwork; (void) delay; return 0; }
int k_work_schedule(struct k_work_delayable *dwork, k_timeout_t delay) { (void) dwork; (void) delay; return 0; }
int k_msleep(int32_t ms) { (void) ms; return 0; }
unsigned int irq_lock(void) { return 0; }
void irq_unlock(unsigned int key) { (void) key; }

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
    while (fgets(line, sizeof line, stdin)) {
        int n;
        if (sscanf(line, "connected %d", &n) == 1) {
            connected = n;
        } else if (strncmp(line, "press", 5) == 0 || strncmp(line, "release", 7) == 0) {
            pin = line[0] == 'p';
            /* The pin's edge interrupt, as button_regist_callback registered it. */
            button_cb_data.handler(usr_btn.port, &button_cb_data, BIT(usr_btn.pin));
        } else if (sscanf(line, "wait %d", &n) == 1 || (strncmp(line, "settle", 6) == 0 && (n = LONG_PRESS_TIME))) {
            for (n /= BUTTON_CHECK_INTERVAL; n > 0; n--) check_button_level(&button_work.work);
        } else if (line[0] != '\n') {
            fprintf(stderr, "unknown command: %s", line);
            return 2;
        }
        fflush(stdout);
    }
    return 0;
}
