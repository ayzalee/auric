package app.auric.chat.data.local

import android.content.Context
import androidx.room.Dao
import androidx.room.Database
import androidx.room.Entity
import androidx.room.Index
import androidx.room.Insert
import androidx.room.OnConflictStrategy
import androidx.room.PrimaryKey
import androidx.room.Query
import androidx.room.Room
import androidx.room.RoomDatabase
import androidx.room.Transaction

/** Room mirror of the domain models. Enums are stored as their names. */
@Entity(tableName = "contacts")
data class ContactEntity(
    @PrimaryKey val id: String,
    val name: String,
    val about: String,
    val isOnline: Boolean = false,
    val isBusiness: Boolean = false,
    val hue: Float = 170f,
)

@Entity(tableName = "chats")
data class ChatEntity(
    @PrimaryKey val id: String,
    val contactId: String,
    val isGroup: Boolean = false,
    val isPinned: Boolean = false,
    val isArchived: Boolean = false,
    val isMuted: Boolean = false,
    val unreadCount: Int = 0,
)

@Entity(
    tableName = "messages",
    indices = [Index("chatId")],
)
data class MessageEntity(
    @PrimaryKey val id: String,
    val chatId: String,
    val senderId: String,
    val isFromMe: Boolean,
    val body: String,
    val timestampMillis: Long,
    val status: String = "SENT",
    val kind: String = "TEXT",
    val replyToId: String? = null,
    val isStarred: Boolean = false,
    val reaction: String? = null,
    val mediaUri: String? = null,
    val durationSeconds: Int = 0,
)

@Entity(tableName = "statuses")
data class StatusEntity(
    @PrimaryKey val id: String,
    val contactId: String,
    val caption: String,
    val timestampMillis: Long,
    val isViewed: Boolean = false,
    val hue: Float = 170f,
)

@Entity(tableName = "calls")
data class CallEntity(
    @PrimaryKey val id: String,
    val contactId: String,
    val direction: String = "INCOMING",
    val isVideo: Boolean = false,
    val timestampMillis: Long,
    val durationSeconds: Int? = null,
)

/** Single-row profile table; the row id is always "me". */
@Entity(tableName = "profile")
data class ProfileEntity(
    @PrimaryKey val id: String = "me",
    val name: String,
    val about: String,
    val phone: String,
)

@Dao
interface AuricDao {
    @Query("SELECT * FROM contacts")
    suspend fun getAllContacts(): List<ContactEntity>

    @Query("SELECT * FROM chats")
    suspend fun getAllChats(): List<ChatEntity>

    @Query("SELECT * FROM messages ORDER BY timestampMillis ASC")
    suspend fun getAllMessages(): List<MessageEntity>

    @Query("SELECT * FROM statuses")
    suspend fun getAllStatuses(): List<StatusEntity>

    @Query("SELECT * FROM calls")
    suspend fun getAllCalls(): List<CallEntity>

    @Query("SELECT * FROM profile WHERE id = 'me' LIMIT 1")
    suspend fun getProfile(): ProfileEntity?

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insertContacts(contacts: List<ContactEntity>)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insertChats(chats: List<ChatEntity>)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insertMessages(messages: List<MessageEntity>)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insertStatuses(statuses: List<StatusEntity>)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insertCalls(calls: List<CallEntity>)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insertProfile(profile: ProfileEntity)

    @Query("DELETE FROM contacts")
    suspend fun deleteContacts()

    @Query("DELETE FROM chats")
    suspend fun deleteChats()

    @Query("DELETE FROM messages")
    suspend fun deleteMessages()

    @Query("DELETE FROM statuses")
    suspend fun deleteStatuses()

    @Query("DELETE FROM calls")
    suspend fun deleteCalls()

    @Query("DELETE FROM profile")
    suspend fun deleteProfile()

    /** Atomically replace the whole snapshot (one write per debounced save). */
    @Transaction
    suspend fun replaceAll(
        contacts: List<ContactEntity>,
        chats: List<ChatEntity>,
        messages: List<MessageEntity>,
        statuses: List<StatusEntity>,
        calls: List<CallEntity>,
        profile: ProfileEntity,
    ) {
        deleteContacts()
        deleteChats()
        deleteMessages()
        deleteStatuses()
        deleteCalls()
        deleteProfile()
        insertContacts(contacts)
        insertChats(chats)
        insertMessages(messages)
        insertStatuses(statuses)
        insertCalls(calls)
        insertProfile(profile)
    }
}

@Database(
    entities = [
        ContactEntity::class,
        ChatEntity::class,
        MessageEntity::class,
        StatusEntity::class,
        CallEntity::class,
        ProfileEntity::class,
    ],
    version = 1,
    exportSchema = false,
)
abstract class AuricDatabase : RoomDatabase() {
    abstract val dao: AuricDao

    companion object {
        fun create(context: Context): AuricDatabase =
            Room.databaseBuilder(
                context.applicationContext,
                AuricDatabase::class.java,
                "auric.db",
            ).build()
    }
}
