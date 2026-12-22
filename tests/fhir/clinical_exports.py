"""Additional disconnected schema checks for the two clinician downloads."""
import base64
import hashlib
import json
from pathlib import Path
import sys
import zipfile
from xml.etree import ElementTree

from jsonschema import Draft6Validator

archive = Path(__file__).with_name("r4-schema.zip")
assert hashlib.sha256(archive.read_bytes()).hexdigest() == "75e5560da3cf503895a44c8ca7af17a83b4cca6c2cb5ba1883d2aec0d1cb5ac6"
with zipfile.ZipFile(archive) as package:
    schema = json.loads(package.read("fhir.schema.json"))
validator = Draft6Validator({"$ref": "#/definitions/Bundle", "definitions": schema["definitions"]})


def links(value, urls):
    if isinstance(value, list):
        for item in value:
            links(item, urls)
    if isinstance(value, dict):
        if "reference" in value:
            assert value["reference"] in urls
        if "div" in value:
            assert ElementTree.fromstring(value["div"]).tag == "{http://www.w3.org/1999/xhtml}div"
        for item in value.values():
            links(item, urls)


def check(bundle):
    validator.validate(bundle)
    entries = bundle["entry"]
    urls = {entry["fullUrl"]: entry["resource"] for entry in entries}
    assert len(urls) == len(entries)
    links(bundle, urls)
    for url, resource in urls.items():
        assert url == "urn:uuid:" + resource["id"]
    if bundle["type"] == "collection":
        assert len(entries) == 9
        for item in entries[1:]:
            o = item["resource"]
            assert o["resourceType"] == "Observation"
            assert urls[o["subject"]["reference"]]["resourceType"] == "Patient"
            assert ("component" in o) != ("valueQuantity" in o)
    else:
        assert bundle["type"] == "document"
        c = entries[0]["resource"]
        assert c["resourceType"] == "Composition"
        assert len(c["section"]) == 1 and c["type"]["coding"][0]["code"] == "419891008"
        doc = urls[c["section"][0]["entry"][0]["reference"]]
        assert doc["resourceType"] == "DocumentReference"
        assert c["subject"] == doc["subject"]
        a = doc["content"][0]["attachment"]
        assert a["contentType"] == "application/pdf"
        pdf = base64.b64decode(a["data"], validate=True)
        assert len(pdf) == a["size"] and pdf.startswith(b"%PDF-")
    print("PASS", bundle["type"], "R4 JSON Schema and references. No profile validation.")


if __name__ == "__main__":
    check(json.load(sys.stdin))
