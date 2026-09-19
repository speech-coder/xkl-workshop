# Authenticaion, Workspaces, Settings and Editing Text Tiers

## Branding

We wish to change the display name of the app from "xklab" to "mxklab" adding "m" for "modern" or "massive" or "marimo". marimo is the Python notebook that eventually we want to integrate all the svelte frontend component cards into. 

## Tiny-auth: Fast and Simple Authentication Service

Authentication shall be passwordless, or magic-link with one-time-passwords (e.g. 6 digits), using the user's email address as the primary identifier. The user will receive a one-time code via email to log in, eliminating the need for a password. Authentication shall work per user (email) and device (browser user agent or device id). The user/device-id pair shall be granted access for 30 days at the time. When a user logs in from a new device, or 30 days have passed, they will go thru the authentication flow via email again.

### User Experience 

In the cloud version, every route and widget of the application shall be protected by authentication. If a user is not authenticated, they will be redirected to the login widget card. The login widget card will prompt the user to enter their email address and will send a magic link to that email address and optionally a 6 digit one time password. The user will then enter the code to log in.

When they login the very first time, they will be directed to the /settings page to set up their preferences and initial workspace. If they have already logged in before, they will be directed to the last page they were on before logging out.

We need to decide what to do in the desktop version, where the user may not have an email address. We can either allow the user to skip authentication, or we can require the user to have an email address and use the same authentication flow as in the cloud version.

### Implementation Notes 

On the frontend, the authentication widget shall be a svelte card that can be embedded also in Marimo, Streamlit, and other web applications. All the other svelte components shall not run if the user is not authenticated. The authentication widget shall be responsive and accessible, and include all help text and instructions for the user to encourage quickest onboarding. The widget shall be styled in CSS to match the branding of the application it is embedded in. 

On the backend, implement an authentication service (e.g. login.officinavoce.it) use Go middleware modular design using the zen-of-go-coding.md design patterns. Configure all required server middleware parameters via yaml config file. Choose a secure algorithm to authenticate users and their devices by email only.

The user data may include user email addresses, one-time codes, device information, login count and last time seen, authentication errors, settings, and preferences. Encrypt sensitive data columns at rest using a secure encryption algorithm. 

Use a mock Go application like mailpit to test authentication email flows locally. We shall be able to test all authentication flows locally without sending real emails. For production, we can use the Resend email API web service that has a free tier for sending one-time codes via email. 

For the db, use bbolt db key-value store: https://github.com/etcd-io/bbolt

browser ──TLS──▶ Caddy ──auth check──▶ tiny-auth-ws (Go + bbolt, 127.0.0.1:9100)
                       │  200 + X-User-Id
                       └──────────────────────▶ xkl-workshop (127.0.0.1:8080)
Caddy: forward_auth 127.0.0.1:9100 { uri /validate; copy_headers X-User-Id }.

xkl-workshop and xkl-ws trusts X-User-Id only because it listens on loopback (or a Unix socket) and the proxy strips any client-supplied copy of that header.

All concerns stay separate. The xkl-ws, xkl-workshop service never touches cookies, credentials or WebAuthn? We may even use the authentication service for garage? 

## Workspaces 

A workspace represents a list of one or more waveform recordings that the user wishes to analyze at the same time. Each recording can be from the local file system or from cloud storage. A waverform can be added to the workspace also by recording it directly from the microphone. For each waveform, the workspace shall store editing session information such as the time instant in the waveform where it was last displayed, and restore the layout. 

### User Experience

The current implemented page shows a drop down list of waveforms.
These shall be chosen among the waveforms in the workspace. That means we need to implement routes client-side: /login, /settings, /workspaces, /workspace/:id,... 


The /workspace shall be a container of one or more waveform display. That means, the current implemented page shall become a "waveform" display that shows the wavefor, the spectrogram, and all the other tracks for one waveform. User shall be able to choose how many tracks to display for each waveform, and there should be a layout that allows organizing one or more waveform containers in a grid with a flex layout. The file shows an example mock up of a flex workspace layout. Each waveform is displayed at its own time instant and interval, and all the user can interact with each of them separately. The workspace state shall include for each waveform what is the time instant, the zoom level, the window interval, what tracks are displayed. The woerkspace state shall be saved in the backend and restored when the user logs in again. 

### Implementation Notes

Extend the current modular and elegant design of responsive and accessible svelte components with the themes (dark, light and sand)

Workspace objects live inside the client-side Svelte application and can be validated using Zop and JsonSchema, and can be stored and retrieved from garage web service as json files, and searched and indexed using the the tiny-finder web service. 

## Settings and Preferences

Extend the Svelte application to store for each user their settings and preferences. Settings include all the spectral analysis parameters, and preferences include the theme (dark, light, sand), the default workspace layout, and other user interface preferences.

### User Experience

There shall be a /settings page where the user can set their preferences and settings globally and for each workspace. Settings can be by user, and a workspace parameter may overwrite the global settings. Settings can be copied from one workspace to another. 

### Implementation Notes

Settings are Json objects by user_id, workspace_id, and json attributes that are stored to the garage. 

## Editing Text Tiers 

This is an important feature for the Svelte application, as it allows users to edit and annotate the waveform recordings with text tiers, in the text tier track. Using the LaMit examples, users shall be able to edit point landmark tiers, interval tiers, and text tiers.

The Svelte application shall assist the user in creating annotation schema rules on the fly, as they annotate the data. An annotation schema shall include the alphabet of the label symbols (ipa symbols, words, phrases) and rules to enforce while annotating, such as containment, e.g. landmarks shall be contained in phonemes, phonemes in syllables, syllables in words, words in phrases, and so on. 

The text tier track shall switch between a "view mode" (the current implementation) and an "edit mode" (new). In the edit mode, the user shall be able to add, delete, and modify text tiers. The user shall be able to select a text tier and edit its label, landmark time, start time, and end time. The user shall be able to add new text tiers by clicking on the waveform display or in the corresponding text tier track, and entering the label. Right now there is a single vertical guide line to move the time instant in the waveform display. In the edit mode, there shall be two colored vertical guide lines to move the start and end time of a text tier. The user shall be able to select a text tier and move it left or right, and the start and end times shall be updated accordingly. The user shall be able to select a text tier and delete it. The user shall be able to select a text tier and modify its label, landmark time, start time, and end time.

### Implementation Notes

Text tiers live inside the client-side Svelte application and can be validated using Zop and JsonSchema, and can be stored and retrieved from garage web service as json files, and searched and indexed using the tiny-finder web service. The Praat TextGrid format and any other text tier formats shall be supported for import and export. 

The server-side web services provided by xlk-workshop, garage, and tiny-finder are responsible for storing, retrieving, searching, and indexing the text tier objects, and be otherwise agnostic of the text tier formats and annotation rules.
