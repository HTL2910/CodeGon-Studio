'use strict';
const assert=require('node:assert/strict');
const intent=require('../src/web/intent.js');
const cases={
 chat:[
  'viết cho tôi code python chào mừng năm mới','làm web có tốn tiền không nhỉ','sửa lỗi chính tả câu này',
  'tao web nhung dung chay','viết bài phân tích về web','tạo app này làm gì vậy','tạo app nhưng chỉ in code ra đây',
  'code python của mình bị lỗi','làm một bài thơ về lập trình web','tạo một app có nút Lưu, không chạy thử',
  'hi','Hi!','hello','hi Gọn','chào bạn','Xin chào, Gọn!','alo','ok','cảm ơn bạn','giờ là mấy giờ','tiếp','bạn đang làm gì vậy',
  'Python là gì','học Python thế nào','hi bạn có biết làm app không','hướng dẫn tạo một website','chỉ giải thích, đừng tạo app',
  'đừng chạy code','Không sửa file nhé','đừng tự tạo web','cho tôi code python chào mừng năm mới','Viết cho tôi một đoạn code Python',
  'cho tôi ví dụ làm web','tạo cho tôi bài thơ về Python','Tạo web là gì','Cách tạo app Flask','tạo website như thế nào',
  'giải thích code file này','Xem giúp mình file này có lỗi gì không?','file main.py đang làm gì','Tại sao lại sửa file main.py',
  'giải thích cách chạy app','run là gì','Chạy web có mất phí không?','npm install express là gì','Bạn có thể làm app không',
  'đánh giá tính năng web','nói về code python', 'tạo app nhưng đừng ghi tệp','chỉ đưa code, không cần chạy','/chat tạo app',
  'what is a web app','how do I run this app','do not create a website','can you explain how to create a website?',
  'mình chỉ hỏi thôi','đừng tự ý sửa code','tại sao mới hi mà đi code app rồi','Tạo bài viết về app iOS',
  'viết tin nhắn cho nhóm web','Tôi chưa muốn tạo app', 'Tạo web có khó không', 'Bạn có biết viết code Python không',
  'làm sao để chạy python','chỉ đọc và giải thích main.py','chạy lệnh này có an toàn không','sửa lỗi này có khó không',
  'viết code Python thế nào','đổi màu nền được không','tạo trang web nhưng không được ghi file','/code hi'
 ],
 generate:[
  'bạn thử viết web đếm số đi','bạn tạo giúp mình một website','Tạo web đếm số','tạo một ứng dụng ghi chú','Viết main.py in tổng các số nguyên','Viết Python lấy datetime.now().year + 1 và in lời chúc mừng năm mới kèm số năm vừa tính. Tối đa 3 dòng.',
  'Tạo API Express trả JSON','Tạo trang Flask chào mừng năm mới','tạo website bán hàng','Làm cho tôi một app ghi chú',
  'Tạo trang HTML có nút id up và thẻ span. Không cần CSS.', 'Viết server.js dùng Express.', 'Tạo Flask app.py. GET / trả trang HTML h1 ghi Xin chào Gọn.',
  'Create a website with a counter','Build a Python app','/code in 123 bằng python','/agent làm đồng hồ',
  'cho tôi code python và chạy thử', 'tạo và chạy web cho mình', 'viết trang web chúc mừng năm mới'
 ],
 run:['chạy','run','run thử tôi xem','run thử code đó tôi xem','chạy lại','chạy file main.py','Chạy thử web','run it'],
 path:['tạo file main.py','tao folder src','Tạo repo demo','Tạo dự án "Xin chào"','thêm thư mục assets','create file src/app.js'],
 view:['mở terminal','Mở Preview','xem mã nguồn'],
 install:['npm install express','pip install -r requirements.txt','chạy pip install flask'],
 folder:['mở thư mục'],
 clarify:['tạo repo','tạo file','Tôi muốn làm web','làm tiếp']
};
let count=0;
function check(s,p,want){
 count++;
 const actual=intent(s,p).kind;
 if(actual!==want){console.error(s,p,actual,'expected',want);process.exitCode=1}
}
for(const [kind,lines] of Object.entries(cases))for(const s of lines)for(const p of [true,false])check(s,p,kind);
for(const s of ['đổi màu nền thành xanh','thêm nút lưu','sửa lỗi file main.py','Chỉ sửa hàm total trong prices.py để bỏ qua số âm trước khi tính tổng. Giữ nguyên main.py.','Trang HTML có nút id flip và đoạn văn id status hiển thị Tắt.','fix bug in main.py','change the button color'])check(s,true,'generate');
assert.equal(intent('chạy main.py').file,'main.py');
assert.equal(intent('tạo file src/Main.py').name,'src/Main.py');
console.log(count,'intent checks');
