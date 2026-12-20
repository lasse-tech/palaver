// SPDX-FileCopyrightText: 2026 lasse tech, Lars Gossard
// SPDX-License-Identifier: AGPL-3.0-or-later

using Windows.ApplicationModel.Activation;
using Windows.UI.ViewManagement;
using Windows.UI.Xaml;
using Windows.UI.Xaml.Controls;

namespace Palaver.Xbox
{
    /// <summary>Application entry point.</summary>
    public sealed partial class App : Application
    {
        public App()
        {
            InitializeComponent();

            // No mouse mode: the controller's buttons reach the page as keydown
            // events (client/src/xbox/bridge.ts) instead of moving a cursor, as
            // in Microsoft's Xbox WebView2 sample. A USB mouse never reaches UWP
            // apps on Xbox anyway.
            RequiresPointerMode = ApplicationRequiresPointerMode.WhenRequested;
        }

        protected override void OnLaunched(LaunchActivatedEventArgs e)
        {
            // Xbox hands UWP apps the TV-safe area by default. Take the whole
            // screen instead and keep clear of the overscan in CSS (app.css,
            // data-tv), the way MainActivity pads the Android WebView.
            ApplicationView.GetForCurrentView().SetDesiredBoundsMode(ApplicationViewBoundsMode.UseCoreWindow);

            if (Window.Current.Content is not Frame frame)
            {
                frame = new Frame();
                Window.Current.Content = frame;
            }

            if (frame.Content is null)
            {
                frame.Navigate(typeof(MainPage), e.Arguments);
            }

            Window.Current.Activate();
        }
    }
}
