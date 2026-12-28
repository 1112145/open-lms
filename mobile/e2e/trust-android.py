"""Add localhost test trust to a disposable, generated Android project only."""
import os
from pathlib import Path
import shutil

source = Path(__file__).resolve().parents[1] / "android/app/src/main"
manifest = source / "AndroidManifest.xml"
text = manifest.read_text()
if text.count("<application ") != 1 or "networkSecurityConfig" in text:
    raise SystemExit("Use a fresh Expo Android project in a disposable checkout")
for directory in ["xml", "raw"]:
    (source / "res" / directory).mkdir(parents=True, exist_ok=True)
shutil.copyfile(Path(os.environ["READER_TLS"]) / "ca.crt", source / "res/raw/reader_ca.crt")
(source / "res/xml/reader_test.xml").write_text("""<network-security-config>
  <domain-config cleartextTrafficPermitted="false">
    <domain includeSubdomains="false">localhost</domain>
    <trust-anchors><certificates src="@raw/reader_ca" /></trust-anchors>
  </domain-config>
</network-security-config>""")
manifest.write_text(text.replace("<application ", '<application android:networkSecurityConfig="@xml/reader_test" '))
