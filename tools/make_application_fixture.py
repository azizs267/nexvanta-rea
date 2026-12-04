"""Synthetic Windows Application event XML for an isolated lab."""
from datetime import datetime, timedelta, timezone
from pathlib import Path
import argparse
import xml.etree.ElementTree as ET

def fixture():
    now=datetime.now(timezone.utc)
    root=ET.Element('Events')
    entries=[('Application Error',1000,{'AppName':'DemoERP.exe','ModuleName':'demo.dll','ExceptionCode':'c0000005','AppPath':r'C:\SECRET_FIXTURE\DemoERP.exe'}),('Application Error',1000,{'AppName':'DemoERP.exe','ModuleName':'demo.dll','ExceptionCode':'c0000005'}),('Windows Error Reporting',1001,{'P1':'SECRET_FIXTURE'}),('Application Hang',1002,{'AppName':'SECRET_FIXTURE'})]
    for i,(provider,event_id,fields) in enumerate(entries,1):
        event=ET.SubElement(root,'Event'); system=ET.SubElement(event,'System')
        ET.SubElement(system,'Provider',Name=provider)
        ET.SubElement(system,'EventID').text=str(event_id)
        ET.SubElement(system,'EventRecordID').text=str(i)
        ET.SubElement(system,'Channel').text='Application'
        ET.SubElement(system,'TimeCreated',SystemTime=(now-timedelta(hours=i)).isoformat())
        data=ET.SubElement(event,'EventData')
        for k,v in fields.items(): ET.SubElement(data,'Data',Name=k).text=v
    return ET.tostring(root,encoding='utf-8',xml_declaration=True)

if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('output',type=Path);args=p.parse_args()
    with args.output.open('xb') as f: f.write(fixture())
