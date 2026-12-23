# Debug for Wailscord

This extension shows what the interface hides about messages, users, servers and almost everything else in [Wailscord](https://github.com/Wailscord/app).

Right-click something and choose Inspect. The inspector shows when it was created, its raw JSON, the fields the client never displays, and which role allows or denies each permission. It also works for apps. For a game in your Library, it shows the creation time and the Library's details.

Messages and profiles show their IDs too. Click the ID of a message to copy it.

To record gateway events and API requests, turn on Capture events in Settings > Debug. The page lists the last 1,000. This log stays in memory. It can contain private messages, so look through entries before you share them. Streamer Mode hides the inspector and the log.

With the [MCP Server](https://github.com/Wailscord/mcp-extension) extension, AI agents can use the inspector if their token allows it.

## Install

In Wailscord, open Settings > Extensions > Browse, find Debug and install it.

## Build

You need Go and Node.js 24.

```sh
npm install
npm run build
go tool wailscord-ext build
```

To try your build, choose Open extensions folder in Settings > Extensions and link the project into it:

```sh
ln -s "$PWD" "<extensions folder>/debug"
```

Then choose Reload and turn the extension on. Run the tests with `npm test` and `go test ./...`.

## License

MIT. See [LICENSE](LICENSE).
