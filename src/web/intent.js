'use strict';
// Only the user's own message is classified. Model output, file content and chat
// history never grant permission to start a task.
function folded(text){
 return text.toLowerCase().normalize('NFD').replace(/\p{M}/gu,'').replaceAll('đ','d').trim().replace(/\s+/g,' ');
}
function intent(raw,project=false){
 const text=raw.trim(), q=folded(text);
 const chat={kind:'chat'}, clarify={kind:'clarify'};
 if(/^\/chat\b/.test(q))return chat;
 const forced=/^\/(?:code|agent)\s+/.test(q);
 const s=q.replace(/^\/(?:code|agent)\s+/,'').replace(/^(?:hi|hello|hey|xin chao|chao)(?: ban| gon)?[,! ]+\s*/,'')
  .replace(/^(?:ban |gon )(?:thu )?(?=(?:lam|viet|tao|sua|chay|xay dung|doi|them)\b)/,'')
  .replace(/^(?:(?:ban |gon )?(?:hay|vui long|lam on|giup (?:toi|minh)|please|can you|could you)\s+)+/,'');
 if(!s||/^(?:hi+|hey+|hello+|alo+|xin chao|chao|cam on|thanks?|ok(?:ay)?|tiep|uh|yes|no)(?: (?:ban|gon|nhe|nha|a|oi|you))*[.!?…]*$/.test(s))return chat;
 // Explicit prohibitions, learning requests and questions take precedence.
 if(/(?:^|[\s,])đừng\b/iu.test(text)||/(?:^|\bnhung |[,.] )(?:dung|khoan)\s/.test(s)||/\b(?:khoan|chua|khong|ko|khong can|khong duoc|chua can|chua muon|khong muon|do not|don'?t|never)\s+(?:tu |tu dong |co |giup |tu y )?(?:tao|viet|code|lam|sua|doi|them|ghi|luu|chay|thuc hien|cai|mo|run|build|create|write|edit|modify|execute|touch)\b/.test(s)
  ||/\b(?:chi (?:can |muon )?(?:hoi|tra loi|in code|viet code mau|hien thi code|dua ma|dan code|giai thich|noi chuyen|tu van|huong dan|xem|doc|dua code|chat)|read[ -]only|just explain|no changes|without (?:writing|running|changing))\b/.test(s)
  ||/^(?:tai sao|vi sao|lam sao|lam the nao|co nen|nen|cach|chi (?:toi|minh)|giai thich|huong dan|phan tich|so sanh|tim hieu|minh hoi|cho (?:toi|minh) hoi|ban (?:co |biet|lam duoc)|co (?:the|biet)|what|where|why|how|can i|explain|describe|review|show me)\b/.test(s)
  ||/\b(?:chinh ta|ngu phap tieng|cau van|bai luan|bai phan tich|bai thuyet trinh|bai bao|tieu luan|viet thu|loi bai hat|bai tho|dich sang)\b/.test(s)
  ||/\b(?:lam gi vay|lam gi the|co kho|khong (?:nhi|vay|ha|a|ban|em|anh|the)|co sao khong|la gi|nhu the nao|the nao|ra sao|de lam gi|duoc khong|co duoc ko|dung khong|phai khong|biet khong|o dau|nghia la gi)\b/.test(s)
  ||/\b(?:khong|ko|k|ha|a|sao|gi|chua|hay khong)[.!…]*$/.test(s)&&/\b(?:co|duoc|biet|can|nen|sao|la|loi|phai|the|gi|chua)\b/.test(s)
  ||/[?？]\s*$/.test(s))return chat;
 if(/^(?:mo (?:thu muc|folder)|open folder)[.!]?$/.test(s))return {kind:'folder'};
 if(/^(?:(?:mo|xem|open|show) )?(terminal|preview|ma nguon|code editor)[.!]?$/.test(s))return {kind:'view',panel:s.includes('terminal')?'termTab':s.includes('preview')?'previewTab':'editTab'};
 if(/^(?:chay|run)(?: (?:lai|thu|di|giup|doan|ma|code|nay|do|tren|vua|roi|viet|cho|toi|minh|xem|nhe|nha|du an|file|web|app|backend|server|flask|node(?:\.js)?|python|it|this|the|again|project))*[.!]?$/.test(s))
  return {kind:'run',snippet:/\b(?:doan|code|ma nay|ma do|vua viet|this)\b/.test(s)};
 const fileRun=/^(?:chạy|chay|run)\s+(?:file\s+)?([\p{L}\p{N}_./-]+\.(?:py|html|[cm]?js))$/iu.exec(text);
 if(fileRun)return {kind:'run',file:fileRun[1]};
 const install=/^(?:(?:chạy|chay|run)\s+)?(pip|npm)\s+(?:install|i)(?:\s+([a-zA-Z0-9@_./=~^<> -]+))?$/i.exec(text);
 if(install&&!/\b(?:hay|hoac|neu|bi loi|loi|failed|error|khong|cach|the nao|nghia|vi sao)\b/.test(s))
  return {kind:'install',manager:install[1].toLowerCase(),names:install[2]||''};
 const path=/^(?:tạo|tao|thêm|them|create|add)\s+(thư mục|thu muc|folder|file|tệp|tep|repo|dự án|du an|project)\s+(?:(?:mới|moi)\s+)?(?:(?:tên|ten)\s+)?(?:["']([\p{L}\p{N}_./ -]+)["']|([\p{L}\p{N}_./-]+))$/iu.exec(text);
 if(path){
  const type=folded(path[1]),name=path[2]||path[3];
  if(/^(?:moi|ten|gi|nao|trong|nhu|o|new|how|loi)$/.test(folded(name)))return clarify;
  return {kind:'path',type:/^(repo|du an|project)$/.test(type)?'repo':/^(folder|thu muc)$/.test(type)?'dir':'file',name};
 }
 if(!forced&&/^(?:viet (?:cho (?:toi|minh|em|anh) |giup (?:toi|minh) )?(?:doan |mau )?code |code (?:python|html|javascript|web)\b.*(?:bi loi|cua (?:toi|minh)|sai o|khong hoat dong))/.test(s)&&!/\b(?:va chay|roi chay|luu vao|ghi vao|trong du an)\b/.test(s))return chat;
 if(/^(?:cho (?:toi|minh|em|anh)|gui|in ra|dua|show|give me|viet (?:cho (?:toi|minh) )?(?:mot )?(?:vi du|mau|doan (?:ma|code)))\b/.test(s)&&!/\b(?:va chay|roi chay|luu vao|ghi vao)\b/.test(s))return chat;
 if(/^(?:(?:viet|tao|lam|sua|doi|them|create|write|make)\s+(?:cho toi |cho minh |giup toi |mot |a |the )*)?\b(?:bai (?:tho|hat|van|viet)|tho|email|thu moi|loi chuc|cau chuyen|doan van|van ban|tin nhan|ke hoach|huong dan|bai tap|poem|story)\b/.test(s))return chat;
 if(forced||/^cho (?:toi|minh|em|anh) (?:code|ma)\b/.test(s)&&/\b(?:va|roi) chay\b/.test(s))return {kind:'generate'};
 const target=/\b(?:app|ung dung|website|web|trang html|game|tro choi|landing page|giao dien|phan mem|chuong trinh|backend|frontend|api|flask|node(?:\.?js)?|express|script|python|html|javascript|dashboard|server)\b|\.(?:py|html|css|[cm]?js)\b/.test(s);
 const build=/^(?:tao|lam|viet|code|lap trinh|xay dung|dung mot|thiet ke|build|create|make|develop|implement|write)\b/.test(s);
 if(build&&target)return {kind:'generate'};
 if(project&&/^(?:chi )?(?:sua|fix|debug|cap nhat|doi|thay|chinh|bo sung|them|nang cap|toi uu|viet lai|lam lai|refactor|change|update|add|modify|replace|improve)\b/.test(s)){
  if(target||/\b(?:loi|bug|error|ham|function|class|nut|button|mau|nen|font|tieu de|menu|navbar|logo|bo cuc|layout|css|file|tep|ma nguon|code|component|test|tinh nang|trang chu|hieu ung|animation|dark mode|che do toi)\b/.test(s))return {kind:'generate'};
  return clarify;
 }
 if(project&&/^trang html co (?:nut|the|doan|hinh)\b/.test(s))return {kind:'generate'};
 if(/^(?:chay|run|tao (?:repo|file|tep|du an|thu muc|folder)|sua loi|fix|lam tiep|sua tiep|lam lai|tiep tuc (?:lam|sua|viet))\b/.test(s))return clarify;
 if(target&&/^(?:minh muon|toi muon|can|muon|app|web|website|code|python|html|sua|them|doi|trang web)\b/.test(s))return {...clarify,canBuild:true};
 return chat;
}
if(typeof module!=='undefined')module.exports=intent;
