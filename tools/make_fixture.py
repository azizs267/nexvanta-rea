"""Generate synthetic System event XML for the local S3 lab only."""
from datetime import datetime, timedelta, timezone
from pathlib import Path
import argparse
import xml.etree.ElementTree as ET

def fixture():
    now = datetime.now(timezone.utc)
    root = ET.Element('Events')
    for i, (provider, event_id, code, minutes_ago) in enumerate([
        ('Microsoft-Windows-Kernel-General', 12, None, 240),
        ('Microsoft-Windows-Kernel-Power', 41, 159, 239),
        ('EventLog', 6008, None, 238),
        ('Microsoft-Windows-WER-SystemErrorReporting', 1001, None, 237),
        ('Microsoft-Windows-Kernel-General', 12, None, 60),
        ('Microsoft-Windows-Kernel-Power', 41, 0, 59),
    ], 1):
        event = ET.SubElement(root, 'Event')
        system = ET.SubElement(event, 'System')
        ET.SubElement(system, 'Provider', Name=provider)
        ET.SubElement(system, 'EventID').text = str(event_id)
        ET.SubElement(system, 'EventRecordID').text = str(i)
        ET.SubElement(system, 'Channel').text = 'System'
        ET.SubElement(system, 'TimeCreated', SystemTime=(now-timedelta(minutes=minutes_ago)).isoformat())
        if code is not None:
            ET.SubElement(ET.SubElement(event, 'EventData'), 'Data', Name='BugcheckCode').text = str(code)
    return ET.tostring(root, encoding='utf-8', xml_declaration=True)

if __name__ == '__main__':
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('output',type=Path);args=p.parse_args()
    with args.output.open('xb') as f: f.write(fixture())
