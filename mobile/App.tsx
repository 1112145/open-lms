import { useEffect, useRef, useState } from 'react';
import { Alert, AppState, Pressable, ScrollView, StyleSheet, Text, TextInput, View } from 'react-native';
import NetInfo from '@react-native-community/netinfo';
import { credentials, read, sync, type Page } from './sync';
import { erase, list, pair, restore, save, type Account } from './storage';

type Course = { id: number; title: string; waits_for: unknown[] };
type Lesson = { id: number; kind: string; locked: boolean; title: string };
const label = { open: 'Đã tải', done: 'Đã hoàn thành', pending: 'Đợi đồng bộ', outdated: 'Cần tải lại' };

export default function App() {
  const [account, setAccount] = useState<Account | null>(null);
  const [origin, setOrigin] = useState('');
  const [code, setCode] = useState('');
  const [pairing, setPairing] = useState(false);
  const [pages, setPages] = useState<Page[]>([]);
  const [courses, setCourses] = useState<Course[]>([]);
  const [active, setActive] = useState<number>();
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const running = useRef(false);
  const selected = pages.find(p => p.lesson === active);

  async function run(work: () => Promise<void>) {
    if (running.current) return;
    running.current = true;
    setBusy(true);
    setMessage('');
    try {
      await work();
    } catch (err) {
      setMessage(err instanceof Error && !(err instanceof TypeError) ? err.message : 'Chưa có kết nối. Bài đã tải vẫn đọc được.');
    } finally {
      running.current = false;
      setBusy(false);
    }
  }

  async function refresh(user: Account) {
    try {
      await sync(user, await list(), save);
      const result = await read<{courses: Course[]}>(user, 'courses');
      setCourses(result.courses.filter(c => !c.waits_for.length));
      setMessage('Đã đồng bộ. Bài thay đổi cần tải và đọc lại.');
    } finally {
      setPages(await list());
    }
  }

  useEffect(() => {
    void run(async () => {
      const user = await restore();
      if (!user) return;
      setAccount(user);
      setOrigin(user.origin);
      setPages(await list());
      await refresh(user);
    });
  }, []);
  useEffect(() => {
    if (!account) return;
    function reconnect() { void run(() => refresh(account!)); }
    const unsub = NetInfo.addEventListener(s => { if (s.isConnected && s.isInternetReachable !== false) reconnect(); });
    const foreground = AppState.addEventListener('change', s => { if (s === 'active') reconnect(); });
    const retry = setInterval(() => {
      if (AppState.currentState === 'active' && pages.some(p => p.state === 'pending')) reconnect();
    }, 60000);
    return () => { unsub(); foreground.remove(); clearInterval(retry); };
  }, [account, pages.some(p => p.state === 'pending')]);

  async function download(course: Course) {
    const path = 'courses/' + course.id;
    const { lessons } = await read<{lessons: Lesson[]}>(account!, path);
    let count = 0;
    try {
      for (const item of lessons) {
        if (item.kind !== 'page' || item.locked || pages.some(p => p.lesson === item.id && p.state === 'pending')) continue;
        const data = await read<Page & {done:boolean}>(account!, path + '/lessons/' + item.id);
        await save({ ...data, state: data.done ? 'done' : 'open' });
        count++;
      }
      setMessage(count ? 'Đã tải ' + count + ' bài đọc.' : 'Chưa có bài đọc nào có thể tải.');
    } finally {
      setPages(await list());
    }
  }

  function button(title: string, press: () => void, key?: number) {
    return <Pressable key={key} accessibilityRole="button" disabled={busy} onPress={press}
      style={({pressed}) => [s.button, {opacity: pressed || busy ? 0.55 : 1}]}>
      <Text style={s.link}>{title}</Text>
    </Pressable>;
  }

  return <ScrollView key={active ?? 'list'} keyboardShouldPersistTaps="handled" style={s.screen} contentContainerStyle={s.column}>
    <Text style={s.brand}>OPEN LMS  /  BÀI ĐỌC</Text>
    {message ? <Text accessibilityLiveRegion="polite" style={s.status}>{message}</Text> : null}
    {busy ? <Text>Đang xử lý…</Text> : null}
    {!account || pairing ? <>
      <Text style={s.title}>Kết nối thiết bị</Text>
      <Text style={s.body}>Trên trang học, mở menu tài khoản rồi chọn Đọc ngoại tuyến. Chỉ nhập địa chỉ của đơn vị bạn.</Text>
      <TextInput style={s.field} autoCapitalize="none" autoCorrect={false} placeholder="https://lms.example.org"
        accessibilityLabel="Địa chỉ LMS" value={origin} onChangeText={setOrigin} />
      <TextInput style={s.field} autoCapitalize="none" autoCorrect={false} secureTextEntry
        placeholder="Mã kết nối" value={code} onChangeText={setCode} />
      {button('Kết nối', () => run(async () => {
        const user = await pair(credentials(origin,code),account);
        setAccount(user);
        setCode('');
        setPairing(false);
        setPages(await list());
        await refresh(user);
      }))}
      {account && button('Quay lại', () => { setPairing(false); setCode(''); })}
    </> : selected ? <>
      {button('‹ Bài đã tải', () => setActive(undefined))}
      <Text style={s.title}>{selected.title}</Text>
      <Text style={s.brand}>{label[selected.state]}</Text>
      <Text selectable style={s.body}>{selected.text}</Text>
      {selected.state === 'open' && button('Đánh dấu đã đọc', () => run(async () => {
        await save({...selected, state:'pending'});
        setPages(await list());
        await refresh(account);
      }))}
    </> : <>
      <Text style={s.title}>Bài đã tải</Text>
      <Text>{account.origin}</Text>
      {!pages.length && <Text style={s.body}>Tải bài đọc từ khóa học bên dưới. Ứng dụng chỉ lưu văn bản. Hãy mở trang học để xem hình, video và làm bài kiểm tra.</Text>}
      {pages.map(p => button(p.title + ' · ' + label[p.state], () => setActive(p.lesson), p.lesson))}
      {button('Đồng bộ tiến độ', () => run(() => refresh(account)))}
      <Text style={s.title}>Khóa học</Text>
      {courses.map(c => button('↓  ' + c.title, () => run(() => download(c)), c.id))}
      <View style={s.footer}>
        {button('Kết nối lại', () => setPairing(true))}
        {button('Xóa dữ liệu trên máy', () => Alert.alert('Xóa cả tiến độ chưa đồng bộ?', 'Để thu hồi mã, ngắt kết nối trên trang học.', [
          {text:'Hủy',style:'cancel'}, {text:'Xóa',style:'destructive',onPress:() => run(async () => {
            await erase(); setAccount(null); setPages([]); setCourses([]); setOrigin('');
          })},
        ]))}
      </View>
    </>}
  </ScrollView>;
}

const s = StyleSheet.create({
  screen: {backgroundColor:'#f6f6f1'},
  column:{paddingHorizontal:22,paddingVertical:72,gap:14,width:'100%',maxWidth:720,alignSelf:'center'},
  brand:{color:'#116451',letterSpacing:1.5,fontWeight:'700',fontSize:13},
  title:{color:'#1b302e',fontSize:28,fontWeight:'700',marginTop:12},
  body:{fontSize:18,lineHeight:29,color:'#253e38'},
  button:{padding:15,borderRadius:12,backgroundColor:'#e0eee8'},
  link:{color:'#105444',fontWeight:'600',fontSize:17},
  status:{backgroundColor:'#fff3cf',padding:12,borderRadius:10,color:'#5f4314'},
  field:{backgroundColor:'white',borderColor:'#9bb7aa',borderWidth:1,padding:14,borderRadius:10,color:'#162927',fontSize:17},
  footer:{gap:10,marginTop:30},
});
