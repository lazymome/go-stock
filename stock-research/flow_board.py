"""Validated, end-labelled Beijing 5-minute snapshots, separate from daily research."""
from __future__ import annotations

import csv
import json
import math
import re
import sqlite3
from contextlib import closing, contextmanager
from datetime import date, timedelta
from pathlib import Path
from statistics import mean

ROOT = Path(__file__).resolve().parent
CONFIG = ROOT / 'flow_config.json'
SLOTS = tuple(f'{m // 60:02d}:{m % 60:02d}' for first, last in
              ((575, 690), (785, 900)) for m in range(first, last + 1, 5))
AMOUNTS = {'CNY': 1, '10k_CNY': 10_000}
CODE = re.compile(r'[0-9]{6}')
TOLERANCE = 0.005


def iso_day(value):
    if not isinstance(value, str) or not re.fullmatch(r'[0-9]{4}-[0-9]{2}-[0-9]{2}', value):
        raise ValueError('日期格式应为 YYYY-MM-DD')
    return date.fromisoformat(value).isoformat()


def codes(values):
    if not isinstance(values, list) or not values or any(not isinstance(c, str) or not CODE.fullmatch(c) for c in values) or len(set(values)) != len(values):
        raise ValueError('证券池须为非空且不重复的六位代码列表')
    return values


def config(path=None):
    data = json.loads(Path(path or CONFIG).read_text(encoding='utf-8-sig'))
    codes(data['etfs'])
    for pool in data.get('industries', {}).values():
        codes(pool)
    calendar = data.get('calendar')
    if calendar:
        dates = [iso_day(d) for d in calendar['dates']]
        if not dates or dates != sorted(set(dates)) or not calendar['source'].strip():
            raise ValueError('交易日历须提供来源和排序去重的交易日期')
    return data


def number(value, *, positive=False, cap=1e16):
    n = float(value)
    if not math.isfinite(n) or n < 0 or n > cap or (positive and n < 1e-8):
        raise ValueError('非有限、负值或超出合理范围的数值')
    return n


def text(value):
    if not isinstance(value, str) or not value.strip():
        raise ValueError('缺少来源或标识')
    return value.strip()


def validate(day, rows, daily):
    """Return validated rows, daily amount, completeness and audit details."""
    daily = number(daily)
    expected = {f'{day} {s}' for s in SLOTS}
    if not rows:
        raise ValueError('无分钟行情')
    bars = {}
    for row in rows:
        stamp = row['datetime']
        if stamp not in expected or stamp in bars:
            raise ValueError(f'重复或非当日有效分钟结束时间: {stamp}')
        o, h, l, c = (number(row[k], positive=True, cap=1e6) for k in ('open', 'high', 'low', 'close'))
        if not l <= min(o, c) <= max(o, c) <= h:
            raise ValueError(f'OHLC 不一致: {stamp}')
        amount = number(row['amount'])
        if 'shares' in row:
            shares = number(row['shares'])
            # The candidate reports lots; allow one lot of volume rounding and a price tick.
            if not max(0, shares - 100) * max(0, l - .001) <= amount <= (shares + 100) * (h + .001):
                raise ValueError(f'成交额与成交量及价格不相容: {stamp}')
        iopv, source = None, None
        if row.get('iopv') or row.get('iopv_datetime') or row.get('iopv_source'):
            if row.get('iopv_datetime') != stamp:
                raise ValueError(f'IOPV 时间不匹配: {stamp}')
            iopv, source = number(row['iopv'], positive=True, cap=1e6), text(row.get('iopv_source'))
        bars[stamp] = (o, h, l, c, amount, iopv, source)
    if not bars:
        raise ValueError('无分钟行情')
    total = math.fsum(b[4] for b in bars.values())
    delta = abs(total - daily) / daily if daily else (None if total else 0)
    full = len(bars) == len(SLOTS)
    if (full or total > daily) and (delta is None or delta > TOLERANCE):
        raise ValueError(f'待核验：成交额对账超差 (分钟 {total:g} 元，日线 {daily:g} 元)')
    return bars, daily, full, {'received': len(bars), 'minute_amount': total,
                              'daily_amount': daily, 'relative_difference': delta,
                              'reason': None if full else f'缺少 {len(SLOTS) - len(bars)} 个分钟；累计不补值'}


class FlowStore:
    def __init__(self, path):
        self.path = path
        with self.connect() as db:
            db.executescript('''
                CREATE TABLE IF NOT EXISTS flow_minutes (
                    provider TEXT NOT NULL, code TEXT NOT NULL, datetime TEXT NOT NULL,
                    open REAL NOT NULL, high REAL NOT NULL, low REAL NOT NULL, close REAL NOT NULL,
                    amount REAL NOT NULL, iopv REAL, iopv_source TEXT,
                    PRIMARY KEY(provider, code, datetime));
                CREATE TABLE IF NOT EXISTS flow_days (
                    provider TEXT NOT NULL, code TEXT NOT NULL, date TEXT NOT NULL,
                    source TEXT NOT NULL, daily_amount REAL NOT NULL, received INTEGER NOT NULL,
                    complete INTEGER NOT NULL, nav REAL, nav_source TEXT,
                    PRIMARY KEY(provider, code, date));
                CREATE INDEX IF NOT EXISTS flow_days_date ON flow_days(date, code);
                CREATE TABLE IF NOT EXISTS flow_attempts (
                    provider TEXT NOT NULL, code TEXT NOT NULL, date TEXT NOT NULL,
                    source TEXT NOT NULL, status TEXT NOT NULL, details TEXT NOT NULL,
                    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
                    PRIMARY KEY(provider, code, date));
                CREATE TABLE IF NOT EXISTS flow_float_shares (
                    code TEXT NOT NULL, effective_date TEXT NOT NULL, disclosed_date TEXT NOT NULL,
                    shares REAL NOT NULL, source TEXT NOT NULL,
                    PRIMARY KEY(code, effective_date, disclosed_date));
            ''')

    @contextmanager
    def connect(self):
        with closing(sqlite3.connect(self.path, timeout=10)) as db, db:
            db.row_factory = sqlite3.Row
            yield db

    def record(self, provider, code, day, source, *, rows=(), daily=None, nav=None, error=None, replace_partial=False):
        text(provider)
        text(source)
        codes([code])
        iso_day(day)
        try:
            if error:
                raise ValueError(error)
            if date.fromisoformat(day).weekday() >= 5:
                raise ValueError('非工作日，不发布分钟快照')
            bars, daily, full, details = validate(day, rows, daily)
            nav_value, nav_source = None, None
            if nav:
                if nav[0] != day:
                    raise ValueError('NAV 日期与行情日期不同')
                nav_value, nav_source = number(nav[1], positive=True, cap=1e6), text(nav[2])
            state = 'complete' if full else 'partial'
        except (ValueError, TypeError, KeyError, OverflowError) as exc:
            state, details = 'rejected', {'reason': str(exc)}
        with self.connect() as db:
            db.execute('BEGIN IMMEDIATE')
            existing = db.execute('SELECT received FROM flow_days WHERE provider=? AND code=? AND date=?',
                                  (provider, code, day)).fetchone()
            publish = state == 'complete' or (state == 'partial' and
                       (existing is None or details['received'] > existing['received'] or replace_partial))
            if publish:
                db.execute('DELETE FROM flow_minutes WHERE provider=? AND code=? AND datetime BETWEEN ? AND ?',
                           (provider, code, f'{day} 00:00', f'{day} 23:59'))
                db.executemany('INSERT INTO flow_minutes VALUES (?,?,?,?,?,?,?,?,?,?)',
                               ((provider, code, stamp, *b) for stamp, b in sorted(bars.items())))
                db.execute('INSERT OR REPLACE INTO flow_days VALUES (?,?,?,?,?,?,?,?,?)',
                           (provider, code, day, source, daily, len(bars), int(full), nav_value, nav_source))
            details['published'] = publish
            db.execute('''INSERT OR REPLACE INTO flow_attempts(provider,code,date,source,status,details)
                          VALUES (?,?,?,?,?,?)''', (provider, code, day, source, state, json.dumps(details)))
        return {'provider': provider, 'code': code, 'date': day, 'status': state, **details}


def read_csv(path, fields):
    with open(path, encoding='utf-8-sig', newline='') as stream:
        reader = csv.DictReader(stream, strict=True)
        names = reader.fieldnames or []
        if len(set(names)) != len(names) or not set(fields.split()).issubset(names):
            raise ValueError(f'CSV 缺少必填列或列名重复；必填：{fields}')
        for row in reader:
            if None in row or any(value is None for value in row.values()):
                raise ValueError(f'CSV 第 {reader.line_num} 行列数不符')
            yield {key: value.strip() for key, value in row.items()}


def import_minutes(store, path):
    fields = 'provider source date code datetime open high low close amount daily_amount price_unit amount_unit'
    groups = {}
    for row in read_csv(path, fields):
        key = (text(row['provider']), codes([row['code']])[0], iso_day(row['date']))
        if key[0].casefold() == 'eastmoney':
            raise ValueError('eastmoney 为在线适配器保留，CSV 请使用独立来源标识')
        text(row['source'])
        groups.setdefault(key, []).append(row)
    if not groups:
        raise ValueError('CSV 没有数据行')
    results = []
    for key, rows in groups.items():
        first = rows[0]
        try:
            metadata = ('source', 'price_unit', 'amount_unit', 'daily_amount')
            if any(r[k] != first[k] for r in rows for k in metadata):
                raise ValueError('同一证券日的来源、单位或日成交额不一致')
            if first['price_unit'] != 'CNY' or first['amount_unit'] not in AMOUNTS:
                raise ValueError('价格须为 CNY，成交额须为 CNY 或 10k_CNY')
            scale = AMOUNTS[first['amount_unit']]
            daily = number(first['daily_amount']) * scale
            navs = {tuple(r.get(k, '') for k in ('nav_date', 'nav', 'nav_source')) for r in rows}
            navs.discard(('', '', ''))
            if len(navs) > 1:
                raise ValueError('同一证券日的 NAV 记录不一致')
            for r in rows:
                r['amount'] = number(r['amount']) * scale
        except ValueError as exc:
            results.append(store.record(*key, first['source'], error=str(exc)))
        else:
            results.append(store.record(*key, first['source'], rows=rows, daily=daily, nav=next(iter(navs), None)))
    return results


def import_shares(store, path):
    rows = []
    seen = set()
    for row in read_csv(path, 'code effective_date disclosed_date free_float_shares unit source'):
        key = (codes([row['code']])[0], iso_day(row['effective_date']), iso_day(row['disclosed_date']))
        if row['unit'] != 'shares' or key in seen:
            raise ValueError('股本单位须为 shares，且不得重复')
        shares = number(row['free_float_shares'], positive=True)
        if not shares.is_integer():
            raise ValueError('股本须为整数股')
        seen.add(key)
        rows.append((*key, shares, text(row['source'])))
    if not rows:
        raise ValueError('CSV 没有股本记录')
    with store.connect() as db:
        db.executemany('INSERT OR REPLACE INTO flow_float_shares VALUES (?,?,?,?,?)', rows)
    return len(rows)

def board_data(db_path, requested=None):
    """Read only validated real snapshots; missing bars stay null and break cumulative paths."""
    from flow_board import FlowStore, config
    cfg = config()
    store = FlowStore(db_path)
    with store.connect() as db:
        latest_row = db.execute("SELECT provider,MAX(date) AS date FROM flow_days GROUP BY provider ORDER BY date DESC,provider LIMIT 1").fetchone()
        latest = latest_row['date'] if latest_row else None
        day = iso_day(requested) if requested else latest
        provider_row = (db.execute("SELECT provider FROM flow_days WHERE date=? GROUP BY provider ORDER BY MAX(complete) DESC,provider LIMIT 1",(day,)).fetchone() if day else None)
        provider = provider_row['provider'] if provider_row else 'eastmoney'
        if not day:
            return {'status': 'uncollected', 'date': None, 'provider': None, 'source': None,
                    'unit': 'CNY', 'coverage': {'covered': 0, 'expected': len(cfg['etfs']),'range': None},
                    'missing_reasons': {c:'尚未采集分钟快照' for c in cfg['etfs']}, 'series': [],
                    'amount_comparison': {'previous_date':None,'history_days':0,'series':[]}, 'basket':None}
        if date.fromisoformat(day).weekday() >= 5:
            return {'status':'uncollected','date':day,'provider':None,'source':None,'unit':'CNY',
                    'coverage':{'covered':0,'expected':len(cfg['etfs']),'range':None},
                    'missing_reasons':{c:'非交易日' for c in cfg['etfs']},'series':[],
                    'amount_comparison':{'previous_date':None,'history_days':0,'series':[]},'basket':None}
        days = db.execute("SELECT * FROM flow_days WHERE provider=? AND date=?",(provider,day)).fetchall()
        by_code = {r['code']:r for r in days}
        previous_day = db.execute("SELECT MAX(date) FROM flow_days WHERE provider=? AND date<? AND complete=1",(provider,day)).fetchone()[0]
        weights = {}
        if previous_day:
            weights = {r['code']:r['daily_amount'] for r in db.execute("SELECT code,daily_amount FROM flow_days WHERE provider=? AND date=? AND complete=1",(provider,previous_day))}
        bars = {}
        for code in cfg['etfs']:
            bars[code] = {r['datetime'][11:]:r for r in db.execute("SELECT * FROM flow_minutes WHERE provider=? AND code=? AND datetime LIKE ? ORDER BY datetime",(provider,code,day+' %'))}
        aggregate, running = [], {c:0.0 for c in cfg['etfs']}
        basket_valid = len(weights)==len(cfg['etfs'])
        base_prices = {c:(bars[c][SLOTS[0]]['open'] if SLOTS[0] in bars[c] else None) for c in cfg['etfs']}
        if any(not base_prices[c] for c in cfg['etfs']): basket_valid=False
        denom = sum(weights.values()) if basket_valid else 0
        for slot in SLOTS:
            entries={c:bars[c].get(slot) for c in cfg['etfs']}
            for code,bar in entries.items():
                if bar: running[code]+=bar['amount']
            basket = None
            if basket_valid and all(entries.values()):
                basket=sum((weights[c]/denom)*(entries[c]['close']/base_prices[c])*1000 for c in cfg['etfs'])
            aggregate.append({'time':slot,'amounts':{c:entries[c]['amount'] if entries[c] else None for c in cfg['etfs']},
                              'cumulative':{c:(running[c] if entries[c] else None) for c in cfg['etfs']},'basket_index':basket})
        prior = db.execute("SELECT DISTINCT date FROM flow_days WHERE provider=? AND date<? AND complete=1 ORDER BY date DESC LIMIT 21",(provider,day)).fetchall()
        history_dates=[r['date'] for r in prior]
        reference_dates=history_dates[:21]
        reference={}
        for historical in reference_dates:
            rows=db.execute("SELECT code,datetime,amount FROM flow_minutes WHERE provider=? AND datetime LIKE ?",(provider,historical+' %')).fetchall()
            indexed={(r['code'],r['datetime'][11:]):r['amount'] for r in rows}
            running_hist={c:0.0 for c in cfg['etfs']}; valid={c:True for c in cfg['etfs']}; by_slot={}
            for slot in SLOTS:
                values={}
                for c in cfg['etfs']:
                    amount=indexed.get((c,slot))
                    if amount is None: valid[c]=False
                    elif valid[c]: running_hist[c]+=amount
                    values[c]=running_hist[c] if valid[c] else None
                by_slot[slot]=values
            reference[historical]=by_slot
        compare=[]
        for i,pt in enumerate(aggregate):
            slot=SLOTS[i]
            same=[sum(reference[hist][slot].values()) for hist in reference_dates
                  if all(reference[hist][slot][c] is not None for c in cfg['etfs'])]
            today_values=[v for v in pt['cumulative'].values() if v is not None]
            previous_values=reference[history_dates[0]][slot] if history_dates else {}
            compare.append({'time':pt['time'],'today':sum(today_values) if len(today_values)==len(cfg['etfs']) else None,
                            'previous':(sum(previous_values.values()) if previous_values and all(previous_values.get(c) is not None for c in cfg['etfs']) else None),
                            'twenty_day_mean':mean(same) if same else None,'history_days':len(same)})
        published=[r for r in days if r['complete']]
        covered=len(published); expected=len(cfg['etfs'])
        return {'status':'complete' if covered==expected else 'partial' if covered else 'uncollected','date':day,
                'provider':provider if days else None,'source':published[0]['source'] if published else (days[0]['source'] if days else None),
                'unit':'CNY','coverage':{'covered':covered,'expected':expected,'range':f'{min((r["datetime"] for d in bars.values() for r in d.values()),default=None)} — {max((r["datetime"] for d in bars.values() for r in d.values()),default=None)}'},
                'missing_reasons':{c:('尚未采集分钟快照' if c not in by_code else f'不完整：{by_code[c]["received"]}/{len(SLOTS)} 根；'+str(json.loads(db.execute('SELECT details FROM flow_attempts WHERE provider=? AND code=? AND date=?',(provider,c,day)).fetchone()[0]).get('reason') or '采集未完整')) for c in cfg['etfs'] if c not in by_code or not by_code[c]['complete']},
                'series':aggregate,'amount_comparison':{'previous_date':history_dates[0] if history_dates else None,'history_days':min(20,len(history_dates[1:])),'series':compare},
                'basket':{'base':1000,'weight_date':previous_day,'weights':weights,'unavailable_reason':None if basket_valid else '缺少所有 ETF 上一完整交易日成交额权重或开盘价'},
                'coverage_percent':{c:round(len(bars[c])/len(SLOTS)*100,1) for c in cfg['etfs']},
                'close_premium':{c:({'date':r['date'],'nav':r['nav'],'source':r['nav_source'],'kind':'close_premium_only'} if r['nav'] is not None else {'available':False,'reason':'无可核验同期 IOPV 或同日 NAV'}) for c,r in by_code.items()}}

