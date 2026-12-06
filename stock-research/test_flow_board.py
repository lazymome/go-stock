import json
import tempfile
import unittest
from datetime import datetime
from pathlib import Path
from urllib.error import URLError
from unittest.mock import patch

import app
from flow_board import FlowStore, SLOTS, validate, import_minutes, board_data
from flow_collect import collect, request_json

class FlowTests(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory(); self.db=Path(self.tmp.name)/'f.db'; self.s=FlowStore(self.db)
        self.day='2026-11-25'
    def tearDown(self): self.tmp.cleanup()
    def rows(self, n=48, amount=1000000):
        return [dict(datetime=f'{self.day} {t}',open=10,high=10.1,low=9.9,close=10,amount=amount) for t in SLOTS[:n]]
    def test_hand_check_slots_and_units(self):
        self.assertEqual(len(SLOTS),48); self.assertEqual(SLOTS[0],'09:35'); self.assertEqual(SLOTS[23],'11:30'); self.assertEqual(SLOTS[24],'13:05'); self.assertEqual(SLOTS[-1],'15:00')
        bars,_,full,_=validate(self.day,self.rows(),48_000_000); self.assertTrue(full); self.assertEqual(sum(b[4] for b in bars.values()),48_000_000)
    def test_reconcile_gap_duplicate_bad_row(self):
        result=self.s.record('eastmoney','510300',self.day,'test',rows=self.rows(47),daily=47_000_000)
        self.assertEqual(result['status'],'partial'); self.assertEqual(result['received'],47)
        with self.assertRaises(ValueError): validate(self.day,self.rows()+[self.rows()[0]],48_000_000)
        bad=self.rows();bad[0]['low']=11
        with self.assertRaises(ValueError): validate(self.day,bad,48_000_000)
        with self.assertRaises(ValueError): validate(self.day,self.rows(),49_000_000)
    def test_csv_idempotent_units(self):
        p=Path(self.tmp.name)/'x.csv'
        p.write_text('provider,source,date,code,datetime,open,high,low,close,amount,daily_amount,price_unit,amount_unit\n'+'\n'.join(f'local,test,{self.day},510300,{r["datetime"]},10,10.1,9.9,10,100,4800,CNY,10k_CNY' for r in self.rows())+'\n',encoding='utf8')
        self.assertEqual(import_minutes(self.s,p)[0]['status'],'complete'); self.assertEqual(import_minutes(self.s,p)[0]['status'],'complete')
        with self.s.connect() as db:self.assertEqual(db.execute('select count(*) from flow_minutes').fetchone()[0],48)
    def test_retry_timeout_once(self):
        calls=[]
        def opener(*a,**k):
            calls.append(k['timeout'])
            if len(calls)==1: raise URLError('timeout')
            class R:
                def __enter__(self):return self
                def __exit__(self,*a):pass
                def read(self,n):return b'{"ok":1}'
            return R()
        self.assertEqual(request_json('https://example.invalid',opener),{'ok':1});self.assertEqual(calls,[10,10])
    def test_failure_preserves_good_snapshot(self):
        self.s.record('eastmoney','510300',self.day,'ok',rows=self.rows(),daily=48_000_000)
        r=self.s.record('eastmoney','510300',self.day,'bad',error='timeout');self.assertFalse(r['published'])
        with self.s.connect() as db:self.assertEqual(db.execute('select count(*) from flow_minutes').fetchone()[0],48)
    def test_weights_index_and_missing_break(self):
        prior='2026-11-24'
        for c,amt in [('510300',1_000_000),('510310',3_000_000),('510330',2_000_000),('159919',4_000_000)]:
            self.s.record('eastmoney',c,prior,'test',rows=[dict(datetime=f'{prior} {t}',open=10,high=10.1,low=9.9,close=10,amount=amt/48) for t in SLOTS],daily=amt)
            rows=self.rows();rows.pop(2)
            self.s.record('eastmoney',c,self.day,'test',rows=rows,daily=47_000_000)
        # 2% delta above reconciliation tolerance rejected for today.
        data=board_data(self.db,self.day)
        self.assertEqual(data['basket']['weights']['510310'],3_000_000)
        self.assertAlmostEqual(data['series'][0]['basket_index'],1000)
        self.assertIsNone(data['series'][2]['amounts']['510300'])
        self.assertIsNone(data['series'][2]['cumulative']['510300'])
    def test_retry_status_retained(self):
        self.assertEqual(self.s.record('eastmoney','510300',self.day,'src',error='timeout')['status'],'rejected')

if __name__=='__main__': unittest.main()



