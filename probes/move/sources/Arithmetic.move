// Values are routed through `opaque` so the compiler cannot constant-fold a
// runtime behaviour into a compile-time error.
module probes::arithmetic {
    public fun opaque<T>(x: T): T { x }
}
