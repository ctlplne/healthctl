"""Local native preview inventory. List only the packages in the model-free bundle."""
import datetime
import hashlib
import json
from pathlib import Path
import sys
import uuid


def inventory(root, pg_source="https://ftp.postgresql.org/pub/source/v16.16/postgresql-16.16.tar.bz2"):
    packages=[]
    relations=[]
    def add(name,version,license="NOASSERTION",location="NOASSERTION"):
        identifier="SPDXRef-"+str(len(packages))
        packages.append(dict(SPDXID=identifier,name=name,versionInfo=version,downloadLocation=location,
                             filesAnalyzed=False,licenseDeclared=license,licenseConcluded="NOASSERTION",copyrightText="NOASSERTION"))
        relations.append(dict(spdxElementId="SPDXRef-0" if len(packages)>1 else "SPDXRef-DOCUMENT",
                              relationshipType="CONTAINS" if len(packages)>1 else "DESCRIBES",relatedSpdxElement=identifier))
    revision=(root/"revision").read_text().strip()
    add("healthctl native preview",revision,"BUSL-1.1")
    add("PostgreSQL","16.16","PostgreSQL",pg_source)
    if (root/"healthctl-reader").is_file():
        add("healthctl-reader",revision,"BUSL-1.1")
        add("Tesseract","5.5.3","Apache-2.0","https://github.com/tesseract-ocr/tesseract/archive/refs/tags/5.5.3.tar.gz")
        add("Leptonica","1.87.0","BSD-2-Clause","https://github.com/DanBloomberg/leptonica/releases/download/1.87.0/leptonica-1.87.0.tar.gz")
        add("English OCR data","sha256:"+hashlib.sha256((root/"eng.traineddata").read_bytes()).hexdigest(),"Apache-2.0")
    if (root/"reader/versions.json").is_file():
        for name,version in sorted(json.loads((root/"reader/versions.json").read_text()).items()):
            add(name,version)
        add("English OCR data","sha256:"+hashlib.sha256((root/"reader/tessdata/eng.traineddata").read_bytes()).hexdigest(),"Apache-2.0")
    seen=set()
    for exe in ["healthctl","healthctl-local"]:
        add(exe,revision,"BUSL-1.1")
        notices=root/"notices"/(exe+"-go")
        for row in (notices/"modules.txt").read_text().splitlines():
            if row not in seen:
                add(*row.split())
                seen.add(row)
    add("Go",(notices/"build-info.txt").read_text().splitlines()[0].split()[-1],"BSD-3-Clause")
    for path,pkg in json.loads(Path("web/package-lock.json").read_text())["packages"].items():
        if path and not pkg.get("dev"):
            add(path.split("node_modules/")[-1],pkg["version"],pkg.get("license","NOASSERTION"),pkg.get("resolved","NOASSERTION"))
    sbom=dict(spdxVersion="SPDX-2.3",dataLicense="CC0-1.0",SPDXID="SPDXRef-DOCUMENT",
              name="healthctl-native-"+revision,documentNamespace="https://spdx.org/spdxdocs/healthctl-"+str(uuid.uuid4()),
              creationInfo=dict(created=datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
                                creators=["Tool: healthctl-native-inventory"]),packages=packages,relationships=relations)
    (root/"notices/native.spdx.json").write_text(json.dumps(sbom,indent=2)+"\n")
    hashes={p.relative_to(root).as_posix():hashlib.sha256(p.read_bytes()).hexdigest()
            for p in sorted(root.rglob("*")) if p.is_file() and p.name!="inventory.json"}
    (root/"inventory.json").write_text(json.dumps(hashes,indent=2)+"\n")


if __name__=="__main__":
    inventory(Path(sys.argv[1]))
