import { FormEvent, useEffect, useState } from "react";

type Request = <T>(path: string, options?: RequestInit) => Promise<T>;
type InspectionKind = "checkin" | "checkout";
type Status = "pending" | "held" | "active" | "checked_out" | "cancelled" | "disputed" | "completed";
type Action = "hold" | "cancel" | "checkin" | "checkout" | "release_deposit" | "open_dispute" | "resolve";
type Booking = {
  id: number;
  listing_title: string;
  date_from: string;
  date_to: string;
  status: Status;
  total: number;
  deposit: number;
  checked_out_at?: string;
};
type Photo = { id: number; room: string; note: string; taken_at: string };
type Inspection = { type: InspectionKind; photos: Photo[] };
type Event = { id: number; to_status: Status; comment: string; created_at: string };
type Review = { id: number; author_id: number; rating: number; text: string; is_published: boolean };
type Dispute = {
  id: number;
  reason: string;
  amount_claimed: number;
  photo_ids: number[];
  status: "open" | "resolved";
  resolution: string;
  amount_withheld: number;
};
type BookingDetail = Booking & {
  role: "guest" | "host" | "moderator";
  actions: Action[];
  rooms: string[];
  inspections: Inspection[];
  events: Event[];
  dispute?: Dispute;
  reviews: Review[];
};

const statuses: Record<Status, string> = {
  pending: "Ожидает подтверждения",
  held: "Оплата удержана",
  active: "Заселение подтверждено",
  checked_out: "Выезд подтверждён",
  cancelled: "Отменено",
  disputed: "Спор по залогу",
  completed: "Завершено",
};

const actions: Record<Action, string> = {
  hold: "Удержать оплату",
  cancel: "Отменить бронь",
  checkin: "Подтвердить заселение",
  checkout: "Подтвердить выезд",
  release_deposit: "Вернуть залог",
  open_dispute: "Открыть спор",
  resolve: "Решить спор",
};

const amountFormat = new Intl.NumberFormat("ru-KZ", { style: "currency", currency: "KZT", maximumFractionDigits: 0 });
const dateFormat = new Intl.DateTimeFormat("ru-KZ", { dateStyle: "medium", timeZone: "UTC" });
const timeFormat = new Intl.DateTimeFormat("ru-KZ", { dateStyle: "medium", timeStyle: "short" });
const amount = (value: number) => amountFormat.format(value);
const date = (value: string) => dateFormat.format(new Date(value));
const timestamp = (value: string) => timeFormat.format(new Date(value));
const message = (error: unknown) => error instanceof Error ? error.message : "Не удалось выполнить запрос";
const jsonPost = (value: object): RequestInit => ({ method: "POST", body: JSON.stringify(value) });

export function BookingForm({ listingId, price, request, onBooked }: {
  listingId: number;
  price: number;
  request: Request;
  onBooked: (id: number) => void;
}) {
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const nights = (Date.parse(to) - Date.parse(from)) / 86400000;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!(nights > 0) || busy) return;
    setBusy(true);
    setError("");
    try {
      const booking = await request<Booking>("/bookings", jsonPost({ listing_id: listingId, date_from: from, date_to: to }));
      onBooked(booking.id);
    } catch (cause) {
      setError(message(cause));
    } finally {
      setBusy(false);
    }
  }

  return (
    <details className="bookingSection">
      <summary>Забронировать квартиру</summary>
      <form className="bookingForm" onSubmit={submit}>
        <div className="bookingFields">
          <label>Заезд<input type="date" value={from} onChange={(event) => setFrom(event.target.value)} required /></label>
          <label>Выезд<input type="date" min={from || undefined} value={to} onChange={(event) => setTo(event.target.value)} required /></label>
        </div>
        {nights > 0 && <p>Аренда: {amount(Math.ceil(price * nights / 30))} · Залог: {amount(price)}</p>}
        {error && <p className="authNotice" role="alert">{error}</p>}
        <div className="actions"><button disabled={busy || !(nights > 0)}>{busy ? "Сохраняю…" : "Создать бронь"}</button></div>
      </form>
    </details>
  );
}

export function BookingsPage({ userId, moderator, initialBookingId, request, apiBase, token }: {
  userId: number;
  moderator: boolean;
  initialBookingId: number | null;
  request: Request;
  apiBase: string;
  token: string;
}) {
  const [bookings, setBookings] = useState<Booking[] | null>(null);
  const [selected, setSelected] = useState(initialBookingId);
  const [detail, setDetail] = useState<BookingDetail | null>(null);
  const [revision, setRevision] = useState(0);
  const [listError, setListError] = useState("");
  const [detailError, setDetailError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    void request<Booking[]>("/bookings", { signal: controller.signal }).then((items) => {
      if (!controller.signal.aborted) {
        setBookings(items);
        setListError("");
      }
    }).catch((error) => {
      if (!controller.signal.aborted) setListError(message(error));
    });
    return () => controller.abort();
  }, [request, revision]);

  useEffect(() => {
    if (selected === null) return;
    const controller = new AbortController();
    void request<BookingDetail>(`/bookings/${selected}`, { signal: controller.signal }).then((item) => {
      if (!controller.signal.aborted) setDetail(item);
    }).catch((error) => {
      if (!controller.signal.aborted) setDetailError(message(error));
    }).finally(() => {
      if (!controller.signal.aborted) setBusy(false);
    });
    return () => controller.abort();
  }, [selected, request, revision]);

  function select(id: number | null) {
    if (id === selected) return;
    setDetail(null);
    setDetailError("");
    setSelected(id);
  }

  async function mutate(path: string, options: RequestInit) {
    if (busy) return;
    setBusy(true);
    setDetailError("");
    try {
      await request(path, options);
      setRevision((value) => value + 1);
    } catch (error) {
      setDetailError(message(error));
      setBusy(false);
    }
  }

  return (
    <div className="shell bookingPage">
      <div className="bookingPageHeader">
        <h1>{moderator ? "Споры по залогу" : "Бронирования"}</h1>
        <button className="linkButton" disabled={busy} onClick={() => {
          setListError("");
          setDetailError("");
          setRevision((value) => value + 1);
        }}>Обновить</button>
      </div>
      <div className="bookingLayout">
        <aside className="bookingList" aria-label={moderator ? "Открытые споры" : "Список бронирований"}>
          {listError && <p className="authNotice" role="alert">{listError}</p>}
          {!bookings && !listError && <p role="status">Загружаю список…</p>}
          {bookings?.length === 0 && <p>{moderator ? "Открытых споров нет." : "У тебя пока нет бронирований."}</p>}
          {bookings?.map((booking) => (
            <button key={booking.id} className="bookingListItem" aria-pressed={selected === booking.id} disabled={busy}
              onClick={() => select(booking.id)}>
              <strong>{booking.listing_title}</strong>
              <span>{date(booking.date_from)} · {date(booking.date_to)}</span>
              <span>{statuses[booking.status]}</span>
            </button>
          ))}
        </aside>
        {selected !== null && (
          <section className="panel bookingDetail" aria-busy={busy}>
            {detailError && <p className="authNotice" role="alert">{detailError}</p>}
            {!detail && !detailError && <p role="status">Загружаю бронирование…</p>}
            {detail && <BookingContent key={detail.id} booking={detail} userId={userId} mutate={mutate}
              busy={busy} apiBase={apiBase} token={token} />}
          </section>
        )}
      </div>
    </div>
  );
}

type Mutate = (path: string, options: RequestInit) => Promise<void>;

function BookingContent({ booking, userId, mutate, busy, apiBase, token }: {
  booking: BookingDetail;
  userId: number;
  mutate: Mutate;
  busy: boolean;
  apiBase: string;
  token: string;
}) {
  const path = `/bookings/${booking.id}`;
  const [showPhotos, setShowPhotos] = useState(booking.role === "moderator");
  const checkin = booking.inspections.find((item) => item.type === "checkin");
  const checkout = booking.inspections.find((item) => item.type === "checkout");
  const inspection = booking.status === "held" && !checkin ? "checkin" : booking.status === "active" && !checkout ? "checkout" : null;
  const dispute = booking.dispute;
  const canReview = booking.checked_out_at && booking.role !== "moderator" && !booking.reviews.some((review) => review.author_id === userId);

  function submit(event: FormEvent<HTMLFormElement>, submitData: (form: FormData) => void) {
    event.preventDefault();
    submitData(new FormData(event.currentTarget));
  }

  return (
    <>
      <div>
        <p className="bookingStatus">{statuses[booking.status]}</p>
        <h2>{booking.listing_title}</h2>
        <p>{date(booking.date_from)} · {date(booking.date_to)}</p>
        <p>Аренда: <strong>{amount(booking.total)}</strong> · Залог: <strong>{amount(booking.deposit)}</strong></p>
        <p className="bookingMuted">Демо-режим: суммы не списываются.</p>
      </div>
      <div className="actions">
        {booking.actions.filter((action) => action !== "open_dispute" && action !== "resolve").map((action) => (
          <button key={action} disabled={busy} className={action === "cancel" ? "secondary" : undefined}
            onClick={() => void mutate(`${path}/actions/${action}`, { method: "POST" })}>{actions[action]}</button>
        ))}
      </div>
      {booking.role === "guest" && inspection && (
        <form key={inspection} className="bookingSection bookingForm" onSubmit={(event) => submit(event, (form) => {
          void mutate(`${path}/inspections`, { method: "POST", body: form });
        })}>
          <h3>{inspection === "checkin" ? "Фотоакт заселения" : "Фотоакт выезда"}</h3>
          <p>Минимум три помещения. JPEG или PNG, до 4 МБ на фото.</p>
          <input type="hidden" name="type" value={inspection} />
          {booking.rooms.map((room) => (
            <div className="bookingFields" key={room}>
              <label>{room}<input type="file" name={`photo:${room}`} accept="image/jpeg,image/png" /></label>
              <label>Заметка: {room}<input name={`note:${room}`} maxLength={300} /></label>
            </div>
          ))}
          <div className="actions"><button disabled={busy}>Сохранить фотоакт</button></div>
        </form>
      )}
      {(checkin || checkout) && (
        <section className="bookingSection">
          <button className="linkButton" aria-expanded={showPhotos} onClick={() => setShowPhotos(!showPhotos)}>
            {showPhotos ? "Скрыть фотоакты" : "Сравнить фотоакты"}
          </button>
          {showPhotos && <>
            <div className="bookingFields bookingCompareHead"><strong>Заселение</strong><strong>Выезд</strong></div>
            {booking.rooms.map((room) => {
              const before = checkin?.photos.find((photo) => photo.room === room);
              const after = checkout?.photos.find((photo) => photo.room === room);
              return (
                <div key={room} className={before && after ? "bookingRoom" : "bookingRoom missing"}>
                  <h3>{room}</h3>
                  <div className="bookingFields">
                    {[before, after].map((photo, index) => photo ? (
                      <div key={index}>
                        <PrivatePhoto apiBase={apiBase} path={`${path}/photos/${photo.id}`} token={token}
                          alt={`${room}: ${index === 0 ? "заселение" : "выезд"}`} />
                        <p className="bookingMuted">{timestamp(photo.taken_at)}</p>
                        {photo.note && <p>{photo.note}</p>}
                        {dispute?.photo_ids.includes(photo.id) && <strong>Фото из спора</strong>}
                      </div>
                    ) : <p key={index} className="bookingMuted">Нет фотографии</p>)}
                  </div>
                </div>
              );
            })}
          </>}
        </section>
      )}
      {booking.actions.includes("open_dispute") && (
        <form className="bookingSection bookingForm" onSubmit={(event) => submit(event, (form) => void mutate(
          `${path}/disputes`, jsonPost({
            reason: form.get("reason"), amount_claimed: Number(form.get("amount")), photo_ids: form.getAll("photo").map(Number),
          }),
        ))}>
          <h3>Спор по залогу</h3>
          <label>Причина<textarea name="reason" maxLength={600} required /></label>
          <label>Сумма удержания, ₸<input name="amount" type="number" min="1" max={booking.deposit} step="1" required /></label>
          <fieldset>
            <legend>Фото из акта выезда</legend>
            {checkout?.photos.map((photo) => <label key={photo.id} className="bookingCheck">
              <input type="checkbox" name="photo" value={photo.id} />{photo.room}
            </label>)}
          </fieldset>
          <div className="actions"><button disabled={busy}>{actions.open_dispute}</button></div>
        </form>
      )}
      {dispute && (
        <section className="bookingSection">
          <h3>{dispute.status === "open" ? "Открытый спор" : "Решение по спору"}</h3>
          <p>{dispute.reason}</p>
          <p>Запрошено к удержанию: {amount(dispute.amount_claimed)}</p>
          {dispute.status === "resolved" && <>
            <p>{dispute.resolution}</p>
            <p>Удержано: {amount(dispute.amount_withheld)} · Возвращено: {amount(booking.deposit - dispute.amount_withheld)}</p>
          </>}
          {booking.actions.includes("resolve") && (
            <form className="bookingForm" onSubmit={(event) => submit(event, (form) => void mutate(
              `/disputes/${dispute.id}/resolve`, jsonPost({ resolution: form.get("resolution"), amount_withheld: Number(form.get("amount")) }),
            ))}>
              <label>Решение<textarea name="resolution" maxLength={600} required /></label>
              <label>Удержать из залога, ₸<input name="amount" type="number" min="0" max={dispute.amount_claimed} step="1" required /></label>
              <div className="actions"><button disabled={busy}>{actions.resolve}</button></div>
            </form>
          )}
        </section>
      )}
      {booking.checked_out_at && booking.role !== "moderator" && (
        <section className="bookingSection">
          <h3>Отзывы</h3>
          {booking.reviews.map((review) => (
            <div className="bookingReview" key={review.id}>
              <strong>{review.author_id === userId ? "Твой отзыв" : "Отзыв второй стороны"} · {review.rating}/5</strong>
              {review.text && <p>{review.text}</p>}
              {!review.is_published && <p className="bookingMuted">Опубликуется после второго отзыва или через 14 дней после выезда.</p>}
            </div>
          ))}
          {canReview && (
            <form className="bookingForm" onSubmit={(event) => submit(event, (form) => void mutate(
              `${path}/reviews`, jsonPost({ rating: Number(form.get("rating")), text: form.get("text") }),
            ))}>
              <label>Оценка<select name="rating" defaultValue="5">
                {[5, 4, 3, 2, 1].map((rating) => <option key={rating} value={rating}>{rating}/5</option>)}
              </select></label>
              <label>Комментарий<textarea name="text" maxLength={600} /></label>
              <div className="actions"><button disabled={busy}>Оставить отзыв</button></div>
            </form>
          )}
        </section>
      )}
      <section className="bookingSection">
        <h3>История бронирования</h3>
        <ol className="bookingTimeline">
          {booking.events.map((event) => <li key={event.id}>
            <strong>{statuses[event.to_status]}</strong>
            <time dateTime={event.created_at}>{timestamp(event.created_at)}</time>
            {event.comment && <p>{event.comment}</p>}
          </li>)}
        </ol>
      </section>
    </>
  );
}

function PrivatePhoto({ apiBase, path, token, alt }: { apiBase: string; path: string; token: string; alt: string }) {
  const [url, setUrl] = useState("");
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    let objectUrl = "";
    setFailed(false);
    setUrl("");
    void fetch(`${apiBase}${path}`, { headers: { Authorization: `Bearer ${token}` }, signal: controller.signal })
      .then((response) => {
        if (!response.ok) throw new Error("Photo request failed");
        return response.blob();
      }).then((blob) => {
        if (controller.signal.aborted) return;
        objectUrl = URL.createObjectURL(blob);
        setUrl(objectUrl);
      }).catch(() => {
        if (!controller.signal.aborted) setFailed(true);
      });
    return () => {
      controller.abort();
      if (objectUrl) URL.revokeObjectURL(objectUrl);
    };
  }, [apiBase, path, token]);

  if (failed) return <p>Не удалось загрузить фото.</p>;
  return url ? <img src={url} alt={alt} onError={() => setFailed(true)} /> : <p role="status">Загружаю фото…</p>;
}
