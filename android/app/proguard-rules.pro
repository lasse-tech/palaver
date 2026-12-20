# SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
# SPDX-License-Identifier: AGPL-3.0-or-later

# ML Kit (Google's code scanner) finds its components through these registrars by reflection: without the
# constructor and getComponents() it misses SharedPrefManager and GmsBarcodeScanning.getClient crashes.
-keep class * implements com.google.firebase.components.ComponentRegistrar { <init>(); java.util.List getComponents(); }
