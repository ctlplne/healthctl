"""Build native components from one archived revision. No image or runtime pulls."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import subprocess
import tempfile

ROOT=Path(__file__).resolve().parents[1]
TARGETS=[("darwin","arm64"),("windows","amd64"),("linux","arm64"),("linux","amd64")]


def digest(path):
    with path.open("rb") as source:
        return hashlib.file_digest(source,"sha256").hexdigest()


def build(folder):
    folder.mkdir(parents=True,exist_ok=False)
    revision=subprocess.check_output(["git","rev-parse","HEAD"],cwd=ROOT,text=True).strip()
    report={"revision":revision,"buildHost":[platform.system(),platform.machine()],
            "go":subprocess.check_output(["go","version"],text=True).strip(),"files":[]}
    with tempfile.TemporaryDirectory() as work:
        archive=Path(work)/"src.tar"
        subprocess.run(["git","archive","--format=tar","-o",archive,revision,"--","cmd","internal","evaluation","go.mod","go.sum"],cwd=ROOT,check=True)
        subprocess.run(["tar","-xf",archive,"-C",work],check=True)
        for system,arch in TARGETS:
            target=folder/f"{system}-{arch}"
            target.mkdir()
            env={k:os.environ[k] for k in ("HOME","PATH","GOCACHE","GOPATH","TMPDIR") if k in os.environ}
            env.update(GOOS=system,GOARCH=arch,CGO_ENABLED="0",GOTOOLCHAIN="local",GOPROXY="off",GOMAXPROCS="2")
            for name in ["healthctl","healthctl-local","healthctl-bundle","healthctl-archive","healthctl-fetch"]:
                path=target/(name+(".exe" if system=="windows" else ""))
                subprocess.run(["go","build","-mod=readonly","-trimpath","-buildvcs=false","-ldflags=-s -w -X github.com/ctlplne/healthctl/internal/buildinfo.revision="+revision,"-o",path,"./cmd/"+name],cwd=work,env=env,check=True)
                info=subprocess.check_output(["go","version","-m",path],env=env,text=True)
                assert "GOOS="+system in info and "GOARCH="+arch in info and "CGO_ENABLED=0" in info
                report["files"].append({"file":path.relative_to(folder).as_posix(),"bytes":path.stat().st_size,"sha256":digest(path)})
                print("Built",system,arch,name,flush=True)
    (folder/"components.json").write_text(json.dumps(report,indent=2)+"\n")


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output",type=Path)
    build(parser.parse_args().output.resolve())
