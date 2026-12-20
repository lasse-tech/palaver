// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

using System;
using System.Globalization;
using System.IO;
using System.Text.Encodings.Web;
using System.Threading.Tasks;
using Microsoft.Web.WebView2.Core;
using Windows.ApplicationModel;
using Windows.Media.Capture;
using Windows.Security.ExchangeActiveSyncProvisioning;
using Windows.System;
using Windows.System.Profile;
using Windows.UI.Xaml;
using Windows.UI.Xaml.Controls;
using Windows.UI.Xaml.Navigation;

namespace Palaver.Xbox
{
    /// <summary>
    /// Hosts the Palaver renderer from the app package (client/dist/xbox, see
    /// client/src/xbox/bridge.ts) in WebView2. The controller needs nothing
    /// here: with mouse mode off (App) and the WebView focused, the console
    /// sends its buttons into the page as keydown events, as in Microsoft's
    /// Media-App-Samples-for-XBOX (WebView2 samples).
    /// </summary>
    public sealed partial class MainPage : Page
    {
        /// <summary>
        /// Origin the packaged renderer is served from; the reserved .example
        /// name never resolves to a real host.
        /// </summary>
        private const string AppHost = "app.palaver.example";

        private static readonly Uri StartUri = new Uri($"https://{AppHost}/index.html");

        public MainPage()
        {
            InitializeComponent();
        }

        protected override async void OnNavigatedTo(NavigationEventArgs e)
        {
            base.OnNavigatedTo(e);

            // Raise the system's microphone consent before the page asks: on
            // Xbox the prompt comes from MediaCapture, not from WebView2.
            await RequestMicrophoneAsync();
            await StartWebViewAsync();
        }

        private static async Task RequestMicrophoneAsync()
        {
            try
            {
                using var capture = new MediaCapture();
                await capture.InitializeAsync(new MediaCaptureInitializationSettings
                {
                    StreamingCaptureMode = StreamingCaptureMode.Audio,
                });
            }
            catch (Exception)
            {
                // Declined or no headset: the page reports it when it asks.
            }
        }

        private async Task StartWebViewAsync()
        {
            // OnNavigatedTo runs before the control is in the live tree, and
            // WinUI 2 does not throw on a failed start: it leaves CoreWebView2
            // null.
            if (!Web.IsLoaded)
            {
                var loaded = new TaskCompletionSource<bool>();
                void OnLoaded(object sender, RoutedEventArgs args)
                {
                    Web.Loaded -= OnLoaded;
                    loaded.TrySetResult(true);
                }
                Web.Loaded += OnLoaded;
                await loaded.Task;
            }

#if DEBUG
            // DevTools from the PC: edge://inspect, "Connect to a remote
            // Windows device", https://<console>:11443 (learn.microsoft.com,
            // "Remote debugging XBOX WebView2 WinUI 2 (UWP) apps").
            Environment.SetEnvironmentVariable(
                "WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS",
                "--enable-features=msEdgeDevToolsWdpRemoteDebugging");
#endif
            await Web.EnsureCoreWebView2Async();
            var core = Web.CoreWebView2;
            if (core is null)
            {
                return;
            }

            core.SetVirtualHostNameToFolderMapping(
                AppHost,
                Path.Combine(Package.Current.InstalledLocation.Path, "www"),
                CoreWebView2HostResourceAccessKind.DenyCors);

            core.Settings.AreDefaultContextMenusEnabled = false;
            core.Settings.IsStatusBarEnabled = false;
            core.Settings.AreBrowserAcceleratorKeysEnabled = false;

            core.PermissionRequested += OnPermissionRequested;
            core.NavigationStarting += OnNavigationStarting;
            core.FrameNavigationStarting += OnFrameNavigationStarting;
            core.NewWindowRequested += OnNewWindowRequested;
            core.NavigationCompleted += OnNavigationCompleted;

            await core.AddScriptToExecuteOnDocumentCreatedAsync(DeviceScript());
            core.Navigate(StartUri.AbsoluteUri);
        }

        /// <summary>
        /// Console model and OS version for the bridge (globalThis.palaverXbox,
        /// client/src/xbox/bridge.ts), shown under Settings › This device.
        /// </summary>
        private static string DeviceScript()
        {
            var model = new EasClientDeviceInformation().SystemProductName;
            if (string.IsNullOrWhiteSpace(model))
            {
                model = "Xbox";
            }

            // DeviceFamilyVersion packs major.minor.build.revision into 16 bits each.
            var packed = ulong.Parse(AnalyticsInfo.VersionInfo.DeviceFamilyVersion, CultureInfo.InvariantCulture);
            var version = $"{packed >> 48}.{(packed >> 32) & 0xFFFF}.{(packed >> 16) & 0xFFFF}.{packed & 0xFFFF}";

            var js = JavaScriptEncoder.Default;
            return $"globalThis.palaverXbox = {{ model: \"{js.Encode(model)}\", osVersion: \"{version}\", arch: \"x64\" }};";
        }

        private static bool IsApp(Uri uri)
        {
            return uri.Scheme == "https" && uri.Host == AppHost;
        }

        /// <summary>
        /// Grants audio to the packaged renderer only; everything else is
        /// refused, as PageChromeClient.kt does on Android.
        /// </summary>
        private void OnPermissionRequested(CoreWebView2 sender, CoreWebView2PermissionRequestedEventArgs args)
        {
            var ours = Uri.TryCreate(args.Uri, UriKind.Absolute, out var origin) && IsApp(origin);
            args.Handled = true;
            args.State = ours && args.PermissionKind == CoreWebView2PermissionKind.Microphone
                ? CoreWebView2PermissionState.Allow
                : CoreWebView2PermissionState.Deny;
        }

        /// <summary>The renderer never leaves the package; links open outside.</summary>
        private async void OnNavigationStarting(CoreWebView2 sender, CoreWebView2NavigationStartingEventArgs args)
        {
            var parsed = Uri.TryCreate(args.Uri, UriKind.Absolute, out var target);
            if (parsed && IsApp(target))
            {
                return;
            }

            args.Cancel = true;
            if (parsed)
            {
                await LaunchAsync(target);
            }
        }

        /// <summary>Frames stay inside the package too; the renderer has none of its own.</summary>
        private void OnFrameNavigationStarting(CoreWebView2 sender, CoreWebView2NavigationStartingEventArgs args)
        {
            args.Cancel = !(Uri.TryCreate(args.Uri, UriKind.Absolute, out var target) && IsApp(target));
        }

        private async void OnNewWindowRequested(CoreWebView2 sender, CoreWebView2NewWindowRequestedEventArgs args)
        {
            args.Handled = true;
            if (Uri.TryCreate(args.Uri, UriKind.Absolute, out var target))
            {
                await LaunchAsync(target);
            }
        }

        private static async Task LaunchAsync(Uri target)
        {
            if (target.Scheme == "https" || target.Scheme == "http" || target.Scheme == "mailto")
            {
                await Launcher.LaunchUriAsync(target);
            }
        }

        /// <summary>
        /// The WebView takes focus only once CoreWebView2 exists: WinUI 2 moves
        /// focus into the browser when the control gains XAML focus then
        /// (WebView2.cpp, HandleGettingFocus/HandleGotFocus → MoveFocus), and
        /// Microsoft's Xbox sample focuses it only after EnsureCoreWebView2Async
        /// for the same reason. Hence IsTabStop="False" in the XAML until here.
        /// </summary>
        private void OnNavigationCompleted(CoreWebView2 sender, CoreWebView2NavigationCompletedEventArgs args)
        {
            if (!Web.IsTabStop)
            {
                Web.IsTabStop = true;
                Web.Focus(FocusState.Programmatic);
            }
        }
    }
}
