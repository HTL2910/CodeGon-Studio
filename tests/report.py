"""Create one offline, standalone, Vietnamese report from benchmark outputs."""
import json,html,statistics,hashlib
from pathlib import Path
here=Path(__file__).resolve().parent
app=here.parent
exe=app/'CodeGon-Studio.exe'
sha=hashlib.sha256(exe.read_bytes()).hexdigest()
names={'io':'Tổng số chẵn qua stdin','repair':'Sửa lời gọi hàm sai tên','module':'Sửa đúng mô-đun, giữ nguyên main.py','large':'Sửa hàm sau 405 dòng chú thích','web':'Bộ đếm và hai lần bấm','flask':'Flask, tiêu đề và API','node':'Express, tiêu đề và API',
       'order':'Giữ thứ tự khi lọc số trùng','fix2':'Sửa mô-đun có phép tính sai','toggle':'Bật, tắt và quay lại trạng thái ban đầu','api2':'Express với dữ liệu khác'}
configs={'lite':'2B','quality':'4B','auto':'Tự động'}
groups=[('baseline','Trước khi tối ưu'),('tuned','Vòng 1'),('final','Vòng 2'),('release','Bản phát hành'),('private','Bài kiểm tra giữ riêng'),('recheck','Thử lại riêng bài web')]
def load(prefix,profile):
    path=here/f'score-{prefix}-{profile}.json'
    data=json.loads(path.read_text(encoding='utf-8'))
    if prefix in ['release','idcheck']:assert data['sha256']==sha,(path,data['sha256'],sha)
    if prefix in ['private','recheck']:assert data['sha256'].startswith('740de2ddd0')
    assert len(data['rows'])=={'private':4,'recheck':1,'idcheck':1}.get(prefix,7)
    return data['rows']
def num(n):
    return ('%.1f'%n).replace('.',',')
def score(rows,limit=600):
    return sum(r['passed'] and r['seconds']<=limit for r in rows)
def table(headers,rows):
    return '<div class="scroll"><table><thead><tr>'+''.join('<th>'+h+'</th>' for h in headers)+'</tr></thead><tbody>'+''.join('<tr>'+''.join('<td>'+v+'</td>' for v in row)+'</tr>' for row in rows)+'</tbody></table></div>'
def pts(rows):
    return f'<b>{score(rows)}/{len(rows)}</b>'
def peak(rows):
    return max(r['mib']['sum'] for r in rows)/1024
def duration(rows):
    return statistics.median(r['seconds'] for r in rows)
def badge(row):
    return '<strong class="pass">Đạt</strong>' if row['passed'] else '<strong class="fail">Trượt</strong>'
data={p:{name:load(p,name) for name in configs if not (p in ['baseline','recheck'] and name=='auto' or p in ['release','private'] and name!='auto')} for p,_ in groups}
a=data['release']['auto']
h=data['private']['auto']
regression=load('idcheck','auto')[0]
title='Gọn Studio · Kết quả lập trình ngoại tuyến'
doc=['''<!doctype html><html lang="vi"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Gọn Studio · Benchmark</title>
<style>
*{box-sizing:border-box}body{margin:auto;max-width:1100px;padding:4vw 3vw;background:#f6f8f5;color:#17392f;font:16px/1.55 "Segoe UI",sans-serif}
h1,h2,h3{letter-spacing:-.035em;line-height:1.2}h1{font-size:clamp(28px,4vw,45px);max-width:850px;margin:.4em 0}
h2{margin-top:2em}p{max-width:860px;color:#48645c}article{background:white;border-radius:15px;border:1px solid #d9e4dc;padding:18px 22px;margin:14px 0}
header{color:#25725b;letter-spacing:.1em;font-weight:650;font-size:13px}.stats{display:grid;grid-template-columns:repeat(4,1fr);gap:12px}
.stats b{font-size:30px;display:block;font-weight:650;margin-top:8px}.stats article{background:#174b40;color:white;font-size:14px}
table{border-collapse:collapse;width:100%;font-size:14px}th,td{white-space:nowrap;text-align:right;padding:12px 9px;border-bottom:1px solid #e5ece7}
td:first-child,th:first-child{text-align:left}th{font-weight:500;color:#527065;background:#f7faf7}
.scroll{overflow:auto}.pass,.fail{padding:2px 9px;border-radius:8px;color:#12654c;background:#dcf3e9;font-weight:600}
.fail{background:#fbe9df;color:#a33b12}summary{cursor:pointer;font-weight:600;margin:10px 0}
code{overflow-wrap:anywhere}details{margin:12px 0}progress{accent-color:#15785f;width:90px;margin-left:8px}
footer{padding-top:24px;font-size:12px;color:#537265}@media(max-width:830px){.stats{grid-template-columns:1fr 1fr}article{padding:13px}.stats article{margin:0}}
#benchmark{background:#fff;border:1px solid #d6e5dc;border-radius:18px;padding:clamp(14px,3vw,36px);font-variant-numeric:tabular-nums}
#benchmark h1{font-size:clamp(23px,3vw,33px);margin:9px 0 5px}
#benchmark p{margin:0;font-size:15px}
.benchrow{display:grid;grid-template-columns:215px minmax(0,1fr) 90px;gap:18px;align-items:center;margin-top:21px}
.series{display:grid;grid-auto-flow:column;grid-auto-columns:1fr;gap:5px;height:29px}
.series i{background:#e7eee9;border-radius:5px}
.series i.ok{background:#75a49b}
.best .series i.ok{background:#08775e}
.benchrow b,.benchrow output{font-size:18px;font-weight:650}
.benchrow small{display:block;color:#526c66;font-size:14px}
.benchrow output{text-align:right;white-space:nowrap}
.benchrow.best b,.benchrow.best output{color:#036b53}
.split{border-top:1px solid #dce6e0;margin-top:24px;padding-top:20px}
.split .series i.ok{background:#486ba5}
.split .series{width:calc(57.142857% - 2px)}
#benchmark .note{margin-top:14px;color:#476057;font-size:14px}
.metrics{display:grid;grid-template-columns:1fr 1fr;gap:12px;margin-top:22px}
.metrics div{padding:14px 18px;background:#e9f5ee;border-radius:12px;color:#275447;font-size:15px}
.metrics b{display:block;font-size:25px;color:#0b533f}
.metrics span{font-size:13px}
.filters{display:flex;gap:6px;flex-wrap:wrap;margin:15px 0}
.filters button{border-radius:8px;font:600 14px "Segoe UI",sans-serif;padding:8px 13px;border:1px solid #c8ddd2;color:#19493d;background:white;cursor:pointer}
.filters [aria-pressed=true]{color:white;background:#14654f;border-color:#14654f}
.quant .series{width:100%;background:#e7eee9;border-radius:6px;display:block}
.quant .series i{display:block;height:100%}
.quant .benchrow output{font-size:16px}
@media(max-width:710px){.benchrow{grid-template-columns:1fr auto;gap:7px 12px}.series{grid-row:2;grid-column:1/-1;height:22px}.benchrow b,.benchrow output{font-size:16px}.metrics div{padding:12px;font-size:13px}.metrics b{font-size:20px}.metrics span{display:block}.benchrow small{font-size:13px}}
</style><main><section id="benchmark"><header>GỌN STUDIO　 /　 BENCHMARK LOCAL</header>
<h1>Số tác vụ lập trình hoàn thành đúng</h1>
<p>Cùng 7 bài trên máy Intel Core i5-14400 · 32 GB RAM · Mỗi ô màu là một bài đạt.</p>''']
def chart_row(title,subtitle,rows,cls=''):
    blocks=''.join('<i class="ok"></i>' if i<score(rows) else '<i></i>' for i in range(len(rows)))
    sec,mem=duration(rows),peak(rows)
    doc.append(f'<div class="benchrow {cls}" data-time="{sec}" data-ram="{mem}"><div><b>{title}</b><small>{subtitle}</small></div><div class="series" aria-hidden="true">{blocks}</div><output>{score(rows)}/{len(rows)}</output></div>')
chart_row('Qwen3.5 2B','Trước tối ưu',data['baseline']['lite'])
chart_row('Qwen3.5 4B','Trước tối ưu',data['baseline']['quality'])
chart_row('Tự động · 2B / 4B','Bản phát hành',a,'best')
chart_row('Kiểm tra độc lập','4 bài khác · Trước khi sửa ID',h,'split')
doc.append('<p class="note">Bài bật/tắt trượt vì sai ID của nút. Gọn đã sửa và đạt khi thử lại. Điểm độc lập vẫn là 3/4.</p>')
doc.append(f'''<div class="metrics"><div><b>{duration(a):.2f} giây</b>Thời gian trung vị <span>· 7 bài chính</span></div><div><b>{peak(a):.2f} GiB</b>RAM đỉnh đo được <span>· 7 bài chính</span></div></div>'''.replace(f'{duration(a):.2f}',f'{duration(a):.2f}'.replace('.',',')).replace(f'{peak(a):.2f}',f'{peak(a):.2f}'.replace('.',',')))
doc.append('''</section>
<div class="filters" role="group" aria-label="Chọn số liệu">
<button data-mode="score" aria-pressed="true">Số bài đạt</button><button data-mode="time" aria-pressed="false">Thời gian trung vị</button><button data-mode="ram" aria-pressed="false">RAM đỉnh</button>
</div><script>
const chart=document.querySelector('#benchmark'), initial=chart.innerHTML;
document.querySelectorAll('.filters button').forEach(btn=>btn.onclick=()=>{
  const key=btn.dataset.mode;
  document.querySelectorAll('.filters button').forEach(b=>b.setAttribute('aria-pressed',String(b===btn)));
  chart.innerHTML=initial;chart.classList.toggle('quant',key!=='score');
  if(key==='score')return;
  const time=key==='time', max=time?25:4;
  chart.querySelector('h1').textContent=btn.textContent+' trên bộ chính';
  chart.querySelector('p').textContent=time?'Thang 0–25 giây. Thời gian tính cả bài trượt và bị ảnh hưởng bởi tải nền.':'Thang 0–4 GiB. Gồm model, Gọn, trình duyệt và tiến trình con.';
  chart.querySelector('.split').remove();
  chart.querySelector('.note').textContent='Mỗi cấu hình chạy một lượt trên 7 bài. Xem bảng bên dưới để đối chiếu với số bài đạt.';
  for(const row of chart.querySelectorAll('.benchrow')){
    const n=Number(row.dataset[key]),bar=document.createElement('i');
    bar.className='ok';bar.style.width=(n/max*100)+'%';
    row.querySelector('.series').replaceChildren(bar);
    row.querySelector('output').textContent=n.toFixed(2).replace('.',',')+(time?' s':' GiB');
  }
});
</script><h2>So sánh trên cùng bảy tác vụ</h2><article>''')
summary=[]
for key,label in groups[:4]:
    for name,rows in data[key].items():
        summary.append([label+' · '+configs[name],pts(rows)+f'<progress value="{score(rows)}" max="7"></progress>',str(score(rows,120)),str(score(rows,300)),str(score(rows,600)),num(duration(rows))+' s',num(peak(rows))+' GiB'])
doc.append(table(['Phiên bản','Đạt','≤ 2 phút','≤ 5 phút','≤ 10 phút','Trung vị','Đỉnh đo'],summary))
doc.append('<p>Thời gian trung vị gồm cả bài trượt. Bản cũ có thể dừng ngay khi gặp tệp quá dài. Không nên diễn giải thời gian thấp khi trượt là chạy nhanh hơn.</p></article>')
if (here/'preview-recheck-web-4.json').exists():
    check=json.loads((here/'preview-recheck-web-4.json').read_text())
    if check['passed'] and not check['errors'] and check['values']==['0','1','2'] and not data['final']['auto'][4]['passed']:
        doc.append('<article><h3>Bài web ở chế độ Tự động</h3><p>Điểm gốc giữ nguyên. Lần chạy đầu gặp lỗi JavaScript do nút chưa có trong trang. Sau khi chuyển từ 2B sang 4B và sửa, Gọn vượt qua cả hai lần bấm, nhưng bộ chấm vẫn giữ lỗi của lần trước. Một phiên trình duyệt mới đã kiểm tra lại đúng các tệp cuối, tắt tự sửa, ghi nhận 0 → 1 → 2 và không có lỗi. Đây là kiểm tra sản phẩm cuối, không phải một lượt sinh mã mới.</p><p>Biên bản kiểm tra lại ở tests/preview-recheck-web-4.json. Bộ chấm đã được sửa để phân biệt lỗi ở từng lần mở trang cho các lượt chạy sau.</p></article>')
doc.append('<h2>Kết quả từng bài</h2><p>Mở từng dòng để xem kết quả, model thực dùng và số lần Gọn phải sửa. Cột RAM cộng bộ nhớ thường trú của các tiến trình liên quan ở cùng thời điểm.</p>')
doc.append('<p>Ghi chú kiểm tra lại ở trên áp dụng cho vòng 2. Sau đó, Gọn điều chỉnh thời điểm tải JavaScript và bỏ chỉ dẫn trùng lặp về CSS. Hai lượt chạy riêng bài web bằng 2B và 4B cùng bộ giữ riêng đều dùng bản trước khi thêm kiểm tra ID. Bản phát hành chạy lại đủ bảy bài ở chế độ Tự động.</p>')
doc.append('<article><h3>Kiểm tra lại sau khi bổ sung đối chiếu ID</h3><p>Bài bật tắt ở bộ giữ riêng trượt do tên nút là flipBtn thay cho flip. Bản phát hành kiểm tra các ID do người dùng nêu và gửi lỗi cho model nếu thiếu. Kết quả dưới đây là lần thử lại sau khi biết lỗi. Điểm 3/4 của lượt độc lập không thay đổi.</p>'+table(['Tác vụ','Kết quả','Số lần sửa','Thời gian'],[[names[regression['case']],badge(regression),str(regression['repairs']),num(regression['seconds'])+' s']])+'</article>')
for prefix,label in [groups[3],groups[4],groups[5],groups[2],groups[0],groups[1]]:
    for name,rows in reversed(list(data[prefix].items())):
        details=[]
        for r in rows:
            mods=r.get('models',[configs[name]])
            details.append([names[r['case']],badge(r),' → '.join(mods) or 'Không gọi',str(len(r['calls'])),str(r['repairs']),num(r['seconds'])+' s',num(r['mib']['sum']/1024)+' GiB'])
        doc.append('<article><details '+('open' if name=='auto' and prefix!='tuned' else '')+'><summary>'+label+' · '+configs[name]+'　'+pts(rows)+'</summary>')
        doc.append(table(['Tác vụ','Kết quả','Model','Lượt gọi','Lần sửa','Thời gian','Đỉnh đo'],details))
        for r in rows:
            if not r['passed']:
                doc.append('<p><b>'+names[r['case']]+'</b>　'+html.escape(r.get('problem') or 'Kết quả hoặc tệp không khớp kiểm thử độc lập.')+'</p>')
        doc.append('</details></article>')
doc.append('''<h2>Cách đo và giới hạn</h2>
<article><p>Đây là bộ kiểm thử cục bộ do dự án xây dựng. Mỗi cấu hình chạy một lượt mỗi đề. Bốn bài giữ riêng được chạy trước khi tinh chỉnh theo kết quả của chúng. Số bài này chưa đủ để suy rộng cho các dự án lớn hoặc xếp hạng model công khai.</p>
<p>Thời gian tính từ lúc bấm chạy hoặc giao việc đến lúc Gọn trả quyền điều khiển, gồm nạp model, sinh mã, cài gói và tự sửa. Trình chấm độc lập tiếp tục kiểm tra đầu vào khác, nội dung tệp, thao tác trình duyệt và dữ liệu API. Thời gian chấm thêm không tính vào độ trễ của Gọn. Chỉ bài đạt đầy đủ mới có điểm.</p>
<p>Đo RAM khoảng 350 ms một lần bằng Windows. Tổng gồm Gọn, llama-server, trình duyệt Chromium thử nghiệm, trình điều khiển Playwright và các tiến trình con. Tổng có thể đếm trùng vùng nhớ dùng chung và bỏ lỡ các đỉnh rất ngắn. Không bao gồm toàn bộ Windows. Một số lượt trùng thời gian kiểm tra bản ZIP và xử lý video trên máy. Không dùng chênh lệch nhỏ về tốc độ để xếp hạng.</p>
<p>Bản cho máy 8 GB chỉ kèm Qwen3.5 2B. Chưa có phép đo trực tiếp trên máy vật lý 8 GB. Nên dùng các phép đo 2B để ước lượng tài nguyên và kiểm tra lại trên máy đích.</p>
<p>Bộ chấm nằm trong tests/score.py. Nên dùng dự án thử và tài khoản Windows riêng cho bài chạy mã thật. Không đặt dữ liệu cá nhân vào dự án thử.</p></article>''')
doc.append('<footer>SHA-256 của CodeGon-Studio.exe　<code>'+sha+'</code></footer></main></html>')
(app/'BENCHMARK-STUDIO.html').write_text('\n'.join(doc),encoding='utf8')
for group,sets in data.items():
    for n,rows in sets.items():print(group,n,score(rows),len(rows),num(duration(rows)),round(peak(rows),2))
