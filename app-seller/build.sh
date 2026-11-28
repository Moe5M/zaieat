#!/usr/bin/env bash
set -euo pipefail
APP_DIR="$(cd "$(dirname "$0")" && pwd)"
TC="$HOME/workspace/redmi-note8-schematics-app/toolchain"
export JAVA_HOME="$TC/jdk"
export PATH="$JAVA_HOME/bin:$PATH"
SDK="$TC/sdk"
BT="$SDK/build-tools/34.0.0"
ANDROID_JAR="$SDK/platforms/android-34/android.jar"
KOTLINC="$HOME/workspace/collab-android-app/toolchain/kotlinc/bin/kotlinc"
STDLIB="$HOME/workspace/collab-android-app/toolchain/kotlinc/lib/kotlin-stdlib.jar"
BUILD="$APP_DIR/build"
rm -rf "$BUILD"; mkdir -p "$BUILD/gen" "$BUILD/classes" "$BUILD/dex"
"$BT/aapt2" compile --dir "$APP_DIR/app/src/main/res" -o "$BUILD/res.zip"
"$BT/aapt2" link -o "$BUILD/base.apk" -I "$ANDROID_JAR" --manifest "$APP_DIR/app/src/main/AndroidManifest.xml" --java "$BUILD/gen" --min-sdk-version 26 --target-sdk-version 34 "$BUILD/res.zip"
find "$BUILD/gen" -name "*.java" > "$BUILD/r-sources.txt"
javac -cp "$ANDROID_JAR" -d "$BUILD/classes" @"$BUILD/r-sources.txt"
"$KOTLINC" -cp "$ANDROID_JAR:$BUILD/classes" -d "$BUILD/app.jar" $(find "$APP_DIR/app/src/main/java" -name "*.kt")
jar cf "$BUILD/r.jar" -C "$BUILD/classes" .
"$BT/d8" --lib "$ANDROID_JAR" --min-api 26 --output "$BUILD/dex" "$BUILD/app.jar" "$BUILD/r.jar" "$STDLIB"
cp "$BUILD/base.apk" "$BUILD/ScrapSeller-unsigned.apk"
cd "$BUILD/dex"; zip -q "$BUILD/ScrapSeller-unsigned.apk" classes.dex; cd "$APP_DIR"
"$BT/zipalign" -f 4 "$BUILD/ScrapSeller-unsigned.apk" "$BUILD/ScrapSeller-aligned.apk"
"$BT/apksigner" sign --ks "$TC/debug.keystore" --ks-pass pass:android --key-pass pass:android --out "$APP_DIR/ScrapSeller.apk" "$BUILD/ScrapSeller-aligned.apk"
"$BT/apksigner" verify "$APP_DIR/ScrapSeller.apk"
"$BT/aapt2" dump badging "$APP_DIR/ScrapSeller.apk" | head -3
ls -lh "$APP_DIR/ScrapSeller.apk"
echo "BUILD OK -> $APP_DIR/ScrapSeller.apk"
