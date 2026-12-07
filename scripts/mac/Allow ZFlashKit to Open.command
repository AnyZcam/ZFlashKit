#!/bin/sh
# macOS marks what was downloaded, and does not open an app that carries the
# mark unless Apple has checked the app. ZFlashKit is not sent to Apple for
# that: this takes the mark off the copy of it in Applications, and opens
# it. It asks for no password and changes nothing else.
#
# Run it after dragging ZFlashKit to Applications.

for app in "/Applications/ZFlashKit.app" "$HOME/Applications/ZFlashKit.app"; do
  if [ -d "$app" ]; then
    if xattr -dr com.apple.quarantine "$app"; then
      echo "ZFlashKit can be opened now."
      open "$app"
      exit 0
    fi
    echo "The mark could not be taken off $app." >&2
    exit 1
  fi
done

echo "ZFlashKit is not in Applications yet."
echo "Drag it there from this window, then run this again."
exit 1
