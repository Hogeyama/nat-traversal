# libwg-go looks its Java side up by name.
-keep class com.wireguard.android.backend.GoBackend { native <methods>; }
-dontwarn javax.annotation.**
