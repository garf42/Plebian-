/* What Omi's button.c needs from Zephyr and from the rest of the firmware, for the
 * host: types and macros shaped like Zephyr's (a characteristic is two attributes,
 * so attrs[1] is its value, as in the firmware), and functions that record what the
 * firmware asks of the radio, the haptic motor and the power switch. Every header
 * button.c includes resolves to this file (firmware_test.go lays out the tree). */
#ifndef PLEBIAN_FIRMWARE_STUBS_H
#define PLEBIAN_FIRMWARE_STUBS_H

#include <errno.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <sys/types.h>

#define BIT(n) (1UL << (n))
#define ARRAY_SIZE(a) (sizeof(a) / sizeof((a)[0]))

/* Logging */
#define LOG_MODULE_REGISTER(...)
#define LOG_INF(...) ((void) 0)
#define LOG_ERR(...) ((void) 0)
#define LOG_WRN(...) ((void) 0)
#define LOG_DBG(...) ((void) 0)
#define LOG_PRINTK(...) ((void) 0)

/* Devicetree and devices */
struct device {
    int ready;
};
extern struct device stub_device;
#define DT_ALIAS(x) 0
#define DT_NODELABEL(x) 0
#define DEVICE_DT_GET(node) (&stub_device)
bool device_is_ready(const struct device *dev);
int pm_device_runtime_get(const struct device *dev);
int pm_device_runtime_put(const struct device *dev);

/* GPIO */
struct gpio_dt_spec {
    const struct device *port;
    int pin;
    int dt_flags;
};
struct gpio_callback;
typedef void (*gpio_callback_handler_t)(const struct device *port, struct gpio_callback *cb, uint32_t pins);
struct gpio_callback {
    gpio_callback_handler_t handler;
    uint32_t pin_mask;
};
#define GPIO_DT_SPEC_GET_OR(node, prop, default_value) default_value
#define GPIO_INPUT 1
#define GPIO_OUTPUT 2
#define GPIO_INT_EDGE_BOTH 1
int gpio_pin_get_dt(const struct gpio_dt_spec *spec);
int gpio_pin_configure_dt(const struct gpio_dt_spec *spec, int flags);
int gpio_pin_interrupt_configure_dt(const struct gpio_dt_spec *spec, int flags);
void gpio_init_callback(struct gpio_callback *cb, gpio_callback_handler_t handler, uint32_t pin_mask);
int gpio_add_callback(const struct device *port, struct gpio_callback *cb);
int gpio_remove_callback(const struct device *port, struct gpio_callback *cb);

/* Kernel. A delayable work item is queued on the harness's clock (harness.c runs the
 * queue as Zephyr's system work queue does: by due time, ties in submission order). */
#define MIN(a, b) (((a) < (b)) ? (a) : (b))
#define CLAMP(val, low, high) (((val) <= (low)) ? (low) : MIN(val, high))
typedef struct {
    int64_t ticks;
} k_timeout_t;
#define K_MSEC(ms) ((k_timeout_t) {(ms)})
#define K_NO_WAIT ((k_timeout_t) {0})
#define K_FOREVER ((k_timeout_t) {-1})
struct k_work {
    int unused;
};
typedef void (*k_work_handler_t)(struct k_work *work);
struct k_work_delayable {
    struct k_work work;
    k_work_handler_t handler;
    int64_t due;
    struct k_work_delayable *next;
};
#define K_WORK_DELAYABLE_DEFINE(name, fn) struct k_work_delayable name = {.handler = (fn)}
int k_work_reschedule(struct k_work_delayable *dwork, k_timeout_t delay);
int k_work_schedule(struct k_work_delayable *dwork, k_timeout_t delay);
int k_msleep(int32_t ms);
int32_t k_sleep(k_timeout_t timeout);
int64_t k_uptime_get(void);
struct k_msgq {
    int unused;
};
struct k_spinlock {
    int unused;
};
typedef int k_spinlock_key_t;
static inline k_spinlock_key_t k_spin_lock(struct k_spinlock *l) { (void) l; return 0; }
static inline void k_spin_unlock(struct k_spinlock *l, k_spinlock_key_t key) { (void) l; (void) key; }
typedef long atomic_t;
static inline atomic_t atomic_get(const atomic_t *a) { return *a; }
static inline atomic_t atomic_inc(atomic_t *a) { return (*a)++; }
static inline atomic_t atomic_dec(atomic_t *a) { return (*a)--; }
static inline void sys_put_le32(uint32_t val, uint8_t dst[4])
{
    for (int i = 0; i < 4; i++) dst[i] = (uint8_t) (val >> (8 * i));
}

/* Bluetooth */
struct bt_conn {
    int unused;
};
void bt_conn_unref(struct bt_conn *conn);
struct bt_uuid {
    uint8_t type;
};
struct bt_uuid_128 {
    struct bt_uuid uuid;
    uint8_t val[16];
};
#define BT_UUID_128_ENCODE(w32, w1, w2, w3, w48) 0
#define BT_UUID_INIT_128(...) {.uuid = {2}}
struct bt_gatt_attr {
    const struct bt_uuid *uuid;
    void *read;
    void *write;
    void *user_data;
    uint16_t perm;
};
struct bt_gatt_service {
    struct bt_gatt_attr *attrs;
    size_t attr_count;
};
#define BT_GATT_CHRC_READ 0x02
#define BT_GATT_CHRC_WRITE 0x08
#define BT_GATT_CHRC_NOTIFY 0x10
#define BT_GATT_PERM_READ 0x01
#define BT_GATT_PERM_WRITE 0x02
#define BT_GATT_CCC_NOTIFY 0x0001
#define BT_GATT_PRIMARY_SERVICE(svc_uuid) {.uuid = (const struct bt_uuid *) (svc_uuid)}
/* A characteristic is its declaration and its value: two attributes. */
#define BT_GATT_CHARACTERISTIC(chr_uuid, props, attr_perm, rd, wr, data) \
    {.uuid = NULL}, {.uuid = (chr_uuid), .read = (void *) (rd), .write = (void *) (wr), .user_data = (data), .perm = (attr_perm)}
#define BT_GATT_CCC(changed, ccc_perm) {.uuid = NULL, .user_data = (void *) (changed), .perm = (ccc_perm)}
#define BT_GATT_SERVICE(attrs_) {.attrs = (attrs_), .attr_count = ARRAY_SIZE(attrs_)}
int bt_gatt_notify(struct bt_conn *conn, const struct bt_gatt_attr *attr, const void *data, uint16_t len);
ssize_t bt_gatt_attr_read(struct bt_conn *conn,
                          const struct bt_gatt_attr *attr,
                          void *buf,
                          uint16_t buf_len,
                          uint16_t offset,
                          const void *value,
                          uint16_t value_len);
int bt_gatt_service_register(struct bt_gatt_service *svc);

/* The rest of the firmware (transport.h, haptic.h, led.h, mic.h, sd_card.h,
 * wdog_facade.h, imu.h, dock_wake.h, end_checkpoint.h) */
struct bt_conn *get_current_connection(void);
struct bt_conn *get_current_connection_ref(void);
bool transport_audio_streaming(struct bt_conn *conn);
uint32_t mic_capture_frame(void);
uint32_t end_checkpoint_marker(bool submitted, uint16_t next_packet);
int dock_wake_enter_system_off(bool button_still_held);
void play_haptic_milli(uint32_t duration);
void haptic_off(void);
void led_off(void);
void mic_off(void);
void transport_off(void);
void speaker_off(void);
void accel_off(void);
void sd_begin_shutdown(void);
bool is_sd_on(void);
void app_sd_off(void);
void watchdog_feed(void);
int watchdog_deinit(void);
void lsm6dsl_time_prepare_for_system_off(void);

#endif
